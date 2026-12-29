#include "engine.h"
#include <stdio.h>
#include <string.h>
#include <dlfcn.h>

#define HEADER(T) {sizeof(T),ShinkiEmuABI_VERSION}
ShinkiEmuBytes span(const char *v) { return (ShinkiEmuBytes){(const unsigned char*)v,v?strlen(v):0}; }
static void emit(void *ctx,const ShinkiEmuLogRecord *r) {
    static atomic_uint warnings;
    if(r && r->level <= 2 && r->message.len && r->message.data &&
       (r->level < 2 || atomic_fetch_add(&warnings,1) < 10))
        fprintf(stderr,"core %u: %.*s\n",r->level,(int)(r->message.len<512?r->message.len:512),r->message.data);
}
static void flush(void *ctx){fflush(stderr);}
static const ShinkiEmuDiagnostics sink={HEADER(ShinkiEmuDiagnostics),NULL,emit,flush};
static int fail(Engine *e,const char *s) {
    snprintf((char*)e->error.message,sizeof(e->error.message),"%s",s);
    e->error.message_len=strlen((char*)e->error.message);
    return -1;
}
static uint32_t cancelled(void *ctx,uint64_t epoch){return atomic_load(&((Engine*)ctx)->stopping);}
static void invalidate(void *ctx,uint64_t epoch,uint64_t context){}
static const void *extension(Engine *e,const char *name,size_t n) {
    const void *table=NULL;
    if(e->api->extension(span(name),1,&table)||!table)return NULL;
    const ShinkiEmuHeader *header=table;
    fprintf(stderr,"%s v%u size %u expect %zu\n", name,header->version,header->size,n);
    if(header->version!=1||header->size<n)return NULL;
    return table;
}
#define EXT(e,k,t) ((const t *)extension((e),(k),sizeof(t)))
static void copyText(char *dest,size_t cap,ShinkiEmuBytes data){
    size_t size=data.len<cap-1?data.len:cap-1;
    if(size&&data.data) memcpy(dest,data.data,size);
    dest[size]=0;
}
int prepare(Engine *e,const char *library,const char *game){
    // One core per helper. ABI descriptors and their storage have process lifetime.
    void *h=dlopen(library,RTLD_NOW|RTLD_LOCAL);
    if(!h)return fail(e,dlerror());
    ShinkiEmuQuery query=(ShinkiEmuQuery)dlsym(h,"shinki_emu_query");
    if(!query||query(4,&e->api)||!e->api)return fail(e,"CoreKit ABI 4 unavailable");
    const ShinkiEmuCoreApi *a=e->api;
    if(a->header.version!=4||a->header.size<sizeof(*a)||a->layout!=ShinkiEmuCORE_LAYOUT||
       !a->describe||!a->open||!a->state||!a->input||!a->close||!a->cancel||!a->extension)
        return fail(e,"Incompatible core layout");
    const ShinkiEmuDiagnosticsSinkV1 *diag=EXT(e,"shinki.emu.diagnostics",ShinkiEmuDiagnosticsSinkV1);
    if(!diag||!diag->initialize)return fail(e,"Missing diagnostics");
    if(diag->initialize(&sink,&e->error))return -1;
    ShinkiEmuDescriptor desc={0};
    if(a->describe(&desc,&e->error))return -1;
    if(desc.header.version!=4||desc.header.size<sizeof(desc)||!desc.behavior)return fail(e,"Bad descriptor");
    copyText(e->family,sizeof(e->family),desc.family_id);
    if(strcmp(e->family,"artemis")!=0||desc.behavior(span("shinki.emu.cpu_surface"),1))
        return fail(e,"An Artemis CPU surface is required");
    fprintf(stderr,"Capabilities: cpu=1 direct=%d text=%d render_extent=%d limit=%ux%u\n",
       !desc.behavior(span("shinki.emu.direct_surface"),1),!desc.behavior(span("shinki.emu.text_hook"),1),
       !desc.behavior(span("shinki.emu.render_extent"),1),desc.render.max.width,desc.render.max.height);
    e->frames=EXT(e,"shinki.emu.cpu_frame",ShinkiEmuCpuFrameV1);
    if(!e->frames||!e->frames->frame)return fail(e,"CPU surface unavailable");
    e->owners=EXT(e,"shinki.module_owner",ShinkiEmuModuleOwnerApi);
    if(e->owners&&(!e->owners->create||!e->owners->destroy||e->owners->create(&e->owner,&e->error)))return -1;
    const ShinkiEmuProbeV1 *probe=EXT(e,"shinki.emu.probe",ShinkiEmuProbeV1);
    if(!probe||!probe->probe)return fail(e,"Missing probe extension");
    ShinkiEmuProbeResult pr={0};
    int result=probe->probe(span(game),&pr,&e->error);
    if(result==ShinkiEmuNO_MATCH){e->noMatch=1;return fail(e,"Game format not recognized");}
    if(result)return -1;
    copyText(e->format,sizeof(e->format),pr.format);
    fprintf(stderr,"CoreKit v4 | %s | %s | %u\n",e->family,e->format,pr.confidence_permyriad);
    return 0;
}
int startSession(Engine *e,const char *game,WindowRequest callback,void *context){
    ShinkiEmuConfigEntry entries[3]={0};
    size_t count=0;
    if(e->scale>1){
        if(e->scale>2)return fail(e,"Invalid scale");
        entries[count++]=(ShinkiEmuConfigEntry){span("resolution_scale"),{.kind=ShinkiEmuVALUE_INTEGER,.integer=e->scale}};
    }
    if(e->archive&&e->archive[0])entries[count++]=(ShinkiEmuConfigEntry){span("archive"),{.kind=ShinkiEmuVALUE_STRING,.text=span(e->archive)}};
    if(e->extra&&e->extra[0])entries[count++]=(ShinkiEmuConfigEntry){span("extra_archive"),{.kind=ShinkiEmuVALUE_STRING,.text=span(e->extra)}};
    ShinkiEmuOpenRequest req={
        .configuration=entries,.configuration_count=count,
        .header=HEADER(ShinkiEmuOpenRequest),.game_path=span(game),.session_epoch=1,
        .window={1280,720,1,1,0},.module_owner=e->owner,
        .host={.header=HEADER(ShinkiEmuHostServices),.cancellation={e,cancelled}}
    };
    if(callback)req.host.window=(ShinkiEmuWindowService){context,callback,invalidate};
    if(e->api->open(&req,&e->session,&e->error))return -1;
    if(!e->session.session||!e->session.output_epoch)return fail(e,"Empty session");
    e->last=(ShinkiEmuFrameIdentity){1,e->session.output_epoch,0};
    return 0;
}
void releaseFrame(ShinkiEmuFrameSurface *f){
    if(f->cpu.release){f->cpu.release(f->cpu.owner); f->cpu=(ShinkiEmuCpuLease){0};}
}
// -1 error, 0 no new frame, 1 valid frame (caller owns lease), 2 clean exit.
int getFrame(Engine *e,ShinkiEmuFrameSurface *f){
    ShinkiEmuSessionState s={0};
    if(e->api->state(e->session.session,&s,&e->error))return -1;
    if(s.state==ShinkiEmuSESSION_FINISHED)return 2;
    if(s.state==ShinkiEmuSESSION_FAILED){e->error=s.error;return -1;}
    if(s.output_epoch&&s.output_epoch!=e->last.output_epoch)e->last=(ShinkiEmuFrameIdentity){1,s.output_epoch,0};
    if(!f)return 0;
    if(e->frames->frame(e->session.session,e->last,f,&e->error)){releaseFrame(f);return -1;}
    if(f->reserved||f->identity.session_epoch!=1||f->identity.output_epoch!=e->last.output_epoch){
        releaseFrame(f);return fail(e,"Invalid frame epoch");
    }
    if(f->state==ShinkiEmuFRAME_PENDING||f->state==ShinkiEmuFRAME_UNCHANGED){releaseFrame(f);return 0;}
    ShinkiEmuSurfaceInfo i=f->info;
    if(f->state!=ShinkiEmuFRAME_READY||!f->identity.generation||i.kind!=ShinkiEmuSURFACE_CPU||
       (i.pixel_format!=ShinkiEmuPIXEL_RGBA8&&i.pixel_format!=ShinkiEmuPIXEL_BGRA8)||
       i.color!=ShinkiEmuCOLOR_SRGB||i.rows!=ShinkiEmuROWS_TOP_DOWN||!i.raster.width||!i.raster.height||i.raster.width>16384||
       i.raster.height>16384||i.stride<i.raster.width*4||i.stride>ShinkiEmuMAX_FRAME_BYTES||
       i.stride*i.raster.height>ShinkiEmuMAX_FRAME_BYTES||i.stride*i.raster.height!=f->cpu.pixels.len||
       !f->cpu.pixels.data||!f->cpu.release){
        releaseFrame(f);return fail(e,"Unsupported surface layout");
    }
    e->last=f->identity;
    return 1;
}
int sendInput(Engine *e,ShinkiEmuInputEvent *event){
    int code=e->api->input(e->session.session,event,1,&e->error);
    return code&&code!=ShinkiEmuSTALE_CONTEXT?-1:0;
}
int finishSession(Engine *e){
    atomic_store(&e->stopping,true);
    int status=0;
    ShinkiEmuError err={0};
    if(e->session.session){
        e->api->cancel(e->session.session);
        status=e->api->close(e->session.session,&err);
        e->session.session=NULL;
    }
    if(e->owner){if(e->owners->destroy(e->owner,&err))status=-1;e->owner=NULL;}
    if(status&&!e->error.message_len)e->error=err;
    return status;
}
