// Standalone macOS regression. No application, window, game or external core.
// mkdir -p build && xcrun clang -O2 -Wall -Werror -fobjc-arc -mmacosx-version-min=14.0 -framework AppKit -framework Metal -framework QuartzCore host/engine.c host/player_test.m -o build/player_test && ./build/player_test
#define HOST_TEST 1
#define main playerMain
#import "player.m"
#undef main
#include <assert.h>

@interface TestWindow : NSObject
@property(getter=isVisible) BOOL visible;
@property(getter=isMiniaturized) BOOL miniaturized;
@property(getter=isKeyWindow) BOOL keyWindow;
@property CGFloat backingScaleFactor;
@property NSWindowOcclusionState occlusionState;
@end
@implementation TestWindow
@end

@interface TestCanvas : Canvas
@property(strong) TestWindow *stub;
@property(strong) id<MTLTexture> output;
@property BOOL missDrawable;
@property(readonly) uint64_t draws, bytes;
@end
@implementation TestCanvas
- (NSWindow *)window { return (NSWindow *)(id)self.stub; }
- (NSSize)convertSizeToBacking:(NSSize)sz {
    CGFloat scale=self.stub.backingScaleFactor ?: 1;
    return NSMakeSize(sz.width*scale,sz.height*scale);
}
- (uint64_t)draws {return _drawn;}
- (uint64_t)bytes {return _bytes;}
- (void)submitFrame {
    if(self.missDrawable)return;
    NSSize size=self.metal.drawableSize;
    if(self.output.width!=size.width||self.output.height!=size.height){
        MTLTextureDescriptor *d=[MTLTextureDescriptor texture2DDescriptorWithPixelFormat:self.metal.pixelFormat
            width:size.width height:size.height mipmapped:NO];
        d.storageMode=MTLStorageModeShared;
        d.usage=MTLTextureUsageRenderTarget;
        self.output=[self.metal.device newTextureWithDescriptor:d];
        assert(self.output);
    }
    [self renderTo:self.output drawable:nil];
}
- (void)checkColor {
    [_fence[_slot] waitUntilCompleted];
    assert(_fence[_slot].status==MTLCommandBufferStatusCompleted);
    unsigned char pixel[4]={0};
    [self.output getBytes:pixel bytesPerRow:4 fromRegion:MTLRegionMake2D(self.output.width/2,self.output.height/2,1,1) mipmapLevel:0];
    assert(pixel[0]==0&&pixel[1]==0&&pixel[2]==255&&pixel[3]==255);
}
@end

typedef struct {
    ShinkiEmuFrameSurface frame;
    ShinkiEmuInputEvent input;
    uint32_t state;
    unsigned polls, acquired, released;
} TestCore;

static ShinkiEmuStatus state(ShinkiEmuSession context,ShinkiEmuSessionState *out,ShinkiEmuError *error){
    TestCore *core=context;
    core->polls++;
    out->state=core->state;
    out->output_epoch=core->frame.identity.output_epoch;
    return ShinkiEmuOK;
}
static void release(void *context){ ((TestCore *)context)->released++; }
static ShinkiEmuStatus frame(ShinkiEmuSession context,ShinkiEmuFrameIdentity last,ShinkiEmuFrameSurface *out,ShinkiEmuError *error){
    TestCore *core=context;
    core->acquired++;
    *out=core->frame;
    out->cpu.owner=core;
    out->cpu.release=release;
    return ShinkiEmuOK;
}
static ShinkiEmuStatus input(ShinkiEmuSession context,const ShinkiEmuInputEvent *event,size_t count,ShinkiEmuError *error){
    ((TestCore *)context)->input=*event;
    return ShinkiEmuOK;
}
static void display(Reader *reader, TestCore *core) {
    core->frame.identity.generation++;
    ShinkiEmuFrameSurface f={0};
    assert([reader pollFrame:&f started:reader.view.last!=nil]==1);
    [reader.view present:f];
    releaseFrame(&f);
    assert(core->acquired==core->released);
}

static unsigned countWaits(Reader *reader) {
    double end=CACurrentMediaTime()+0.5;
    unsigned count=0;
    while(CACurrentMediaTime()<end){
        [reader waitForFrame:YES];
        count++;
    }
    return count;
}

int main(void){
    @autoreleasepool {
        const ShinkiEmuCoreApi api={.state=state,.input=input};
        const ShinkiEmuCpuFrameV1 frames={.frame=frame};
        const uint32_t width=1281,height=720,stride=width*4;
        unsigned char *pixels=calloc(stride+12,height);
        assert(pixels);
        for(size_t i=0;i<stride*height;i+=4)pixels[i]=255;
        TestCore core={.state=ShinkiEmuSESSION_RUNNING,.frame={
            .state=ShinkiEmuFRAME_READY,.identity={1,1,0},
            .info={.raster={width,height},.stride=stride,.kind=ShinkiEmuSURFACE_CPU,
                .color=ShinkiEmuCOLOR_SRGB,.rows=ShinkiEmuROWS_TOP_DOWN,.pixel_format=ShinkiEmuPIXEL_RGBA8},
            .cpu={.pixels={pixels,stride*height}}
        }};
        Reader *reader=[Reader new];
        reader->_engine.api=&api;
        reader->_engine.frames=&frames;
        reader->_engine.session.session=&core;
        TestCanvas *view=[[TestCanvas alloc] initWithFrame:NSMakeRect(0,0,320,180)];
        reader.view=view;
        view.reader=reader;
        assert([view configure]);
        view.stub=[TestWindow new];
        view.stub.visible=YES;
        view.stub.backingScaleFactor=1;
        view.stub.occlusionState=NSWindowOcclusionStateVisible;
        [view signalWindow];
        for(int i=0;i<120;i++)display(reader,&core);
        assert(view.draws==1&&view.bytes==stride*height);
        [view checkColor];
        printf("Static %ux%u: generations=%u draws=%llu bytes=%llu\n",width,height,core.acquired,view.draws,view.bytes);

        // A different stride and noisy padding must not hide a changed last pixel.
        for(int y=height-1;y>=0;y--)memmove(pixels+y*(stride+12),pixels+y*stride,stride);
        core.frame.info.stride+=12;
        core.frame.cpu.pixels.len=(stride+12)*height;
        pixels[stride]=33;
        display(reader,&core);
        pixels[stride]=44;
        display(reader,&core);
        for(int i=0;i<120;i++)[view signalWindow];
        assert(view.draws==1&&view.bytes==stride*height);
        pixels[core.frame.cpu.pixels.len-16]=1;
        display(reader,&core);
        assert(view.draws==2);
        uint64_t uploaded=view.bytes;
        core.frame.info.logical=(ShinkiEmuExtent){4,3};
        display(reader,&core);
        assert(view.draws==3&&view.bytes==uploaded);
        [view pointer:NSMakePoint(0,90) button:1 pressed:YES];
        assert([reader deliver]==0&&core.input.kind==ShinkiEmuINPUT_WINDOW);
        [view pointer:NSMakePoint(160,90) button:1 pressed:YES];
        assert([reader deliver]==0&&core.input.kind==ShinkiEmuINPUT_POINTER_BUTTON);
        assert(core.input.displayed.generation==core.frame.identity.generation);
        assert(core.input.x==width*.5&&core.input.y==height*.5);

        view.stub.backingScaleFactor=2;
        [view signalWindow];
        [view updateDrawable];
        assert(view.output.width==640&&view.output.height==360&&view.draws==4&&view.bytes==uploaded);
        view.stub.occlusionState=0;
        [view signalWindow];
        unsigned acquired=core.acquired, polls=core.polls;
        ShinkiEmuFrameSurface f={0};
        for(int i=0;i<120;i++)assert([reader pollFrame:&f started:YES]==0);
        assert(core.polls-polls==120&&core.acquired==acquired&&view.draws==4);
        printf("Occluded: %u state checks, %u leases acquired\n",core.polls-polls,core.acquired-acquired);
        core.state=ShinkiEmuSESSION_FINISHED;
        assert([reader pollFrame:&f started:YES]==2);
        core.state=ShinkiEmuSESSION_FAILED;
        assert([reader pollFrame:&f started:YES]==-1);
        core.state=ShinkiEmuSESSION_RUNNING;
        view.stub.occlusionState=NSWindowOcclusionStateVisible;
        view.missDrawable=YES;
        [view signalWindow];
        view.missDrawable=NO;
        display(reader,&core);
        assert(view.draws==5&&view.bytes==uploaded);
        [view checkColor];
        core.frame.identity.output_epoch++;
        display(reader,&core);
        assert(view.draws==6&&view.bytes>uploaded);
        for(int i=0;i<120;i++){
            pixels[0]=i;
            display(reader,&core);
        }
        assert(view.draws==126);
        [view checkColor];
        printf("Changed first pixel: generations=120 draws=%llu\n",view.draws-6);
        core.frame.reserved=1;
        assert([reader pollFrame:&f started:YES]==-1);
        assert(!f.cpu.release&&core.released==core.acquired);
        free(pixels);

        // Report timings without asserting scheduler-dependent counts.
        Reader *quiet=[Reader new];
        unsigned idle=countWaits(quiet);
        [quiet noteActivity];
        printf("Waits per 0.5s: idle=%u active=%u\n",idle,countWaits(quiet));
    }
}
