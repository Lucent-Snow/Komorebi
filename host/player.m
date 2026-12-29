// A small macOS host for ShinkiEMU CoreKit v4. One game per child process.
#import <AppKit/AppKit.h>
#import <Metal/Metal.h>
#import <QuartzCore/QuartzCore.h>
#import "engine.h"
#include <math.h>

// Playback exit codes consumed by the launcher. --probe has its own contract.
enum { PlayerNoFrame=4, PlayerCancelled=5 };

@class Reader;
static NSString *stringOf(ShinkiEmuBytes b) {
    if (!b.data || !b.len || b.len > 65536) return @"";
    return [[NSString alloc] initWithBytes:b.data length:b.len encoding:NSUTF8StringEncoding] ?: @"";
}
static NSRect fitted(NSSize screen, double aspect) {
    CGFloat w=MIN(screen.width, screen.height * aspect);
    CGFloat h=w/aspect;
    return NSMakeRect((screen.width-w)*.5,(screen.height-h)*.5,w,h);
}

// Compare only pixel bytes. Batch tightly packed rows for the static case.
static NSUInteger matchingRows(const unsigned char *a, NSUInteger pitch, const unsigned char *b,
                               NSUInteger stride, NSUInteger rowBytes, NSUInteger rows) {
    NSUInteger y=0;
    if(pitch==rowBytes&&stride==rowBytes){
        const NSUInteger batch=64;
        for(;y+batch<=rows;y+=batch)
            if(memcmp(a+y*pitch,b+y*stride,rowBytes*batch)!=0)break;
    }
    for(;y<rows;y++)
        if(memcmp(a+y*pitch,b+y*stride,rowBytes)!=0)break;
    return y;
}

@interface Canvas : NSView {
    // All ownership changes and submissions are serialized on the AppKit thread.
    // The latest command buffer for each slot fences all prior reads on this queue.
    id<MTLBuffer> _storage[2];
    id<MTLTexture> _textures[2];
    id<MTLCommandBuffer> _fence[2];
    NSUInteger _slot;
    BOOL _submitted;
    BOOL _retryScheduled;
    NSSize _drawableSize;
    CGFloat _backingScale;
#ifdef HOST_TEST
    double _sampleStart;
    uint64_t _received, _drawn, _reused, _bytes;
#endif
}
@property(weak) Reader *reader;
@property(strong) NSTrackingArea *tracking;
@property(strong) id<MTLCommandQueue> queue;
@property(strong) id<MTLRenderPipelineState> pipeline;
@property(strong) CAMetalLayer *metal;
@property(strong) id<MTLTexture> last;
@property(assign) ShinkiEmuFrameIdentity displayed;
@property(assign) double aspect;
@property(assign) BOOL controlHeld;
- (BOOL)configure;
- (void)present:(ShinkiEmuFrameSurface)frame;
- (void)signalWindow;
@end

@interface Reader : NSObject <NSApplicationDelegate,NSWindowDelegate> {
@public Engine _engine;
    atomic_bool _pendingFrame;
    atomic_bool _background;
@private
    atomic_bool _firstFrame;
    NSCondition *_activity;
    double _activeUntil;
}
@property(strong) NSWindow *window;
@property(strong) Canvas *view;
@property(strong) NSString *game;
@property(strong) NSString *library;
@property(strong) NSString *label;
@property(strong) NSMutableArray *events;
@property(strong) NSTextField *loadLabel;
@property(strong) NSAlert *modal;
@property BOOL done;
@property BOOL quitting;
@property(readonly) BOOL firstFrame;
@property int status;
@property(copy) NSString *test;
- (void)queueEvent:(ShinkiEmuInputEvent)input physical:(NSString*)physical logical:(NSString*)logical;
- (void)noteActivity;
- (void)observeDrawable:(id<MTLDrawable>)drawable;
- (void)stop;
@end

@implementation Canvas
- (BOOL)isFlipped { return YES; }
- (BOOL)acceptsFirstResponder { return YES; }
- (BOOL)acceptsFirstMouse:(NSEvent*)e { return YES; }
- (BOOL)configure {
    self.aspect=16.0/9;
    id<MTLDevice> device=MTLCreateSystemDefaultDevice();
    if (!device) return NO;
    CAMetalLayer *metal=CAMetalLayer.layer;
    metal.device=device;
    metal.pixelFormat=MTLPixelFormatBGRA8Unorm;
    metal.framebufferOnly=YES;
    metal.displaySyncEnabled=YES;
    metal.maximumDrawableCount=3;
    CGColorSpaceRef cs=CGColorSpaceCreateWithName(kCGColorSpaceSRGB);
    metal.colorspace=cs;
    CGColorSpaceRelease(cs);
    self.queue=[device newCommandQueue];
    self.metal=metal;
    self.layer=metal;
    self.wantsLayer=YES;
    NSString *source=@"#include <metal_stdlib>\nusing namespace metal;\n"
    "struct V {float4 pos [[position]];float2 uv;};"
    "vertex V vs(uint k [[vertex_id]]) {float2 t=float2(k&1,k>>1);return {float4(2*t.x-1,1-2*t.y,0,1),t};}"
    "fragment float4 fs(V f [[stage_in]],texture2d<float> tex [[texture(0)]]){"
    "constexpr sampler s(filter::linear, address::clamp_to_edge);return float4(tex.sample(s,f.uv).rgb,1);}";
    NSError *err=nil;
    id<MTLLibrary> lib=[device newLibraryWithSource:source options:nil error:&err];
    if(!lib){NSLog(@"Metal %@",err);return NO;}
    MTLRenderPipelineDescriptor *pd=[MTLRenderPipelineDescriptor new];
    pd.vertexFunction=[lib newFunctionWithName:@"vs"];
    pd.fragmentFunction=[lib newFunctionWithName:@"fs"];
    pd.colorAttachments[0].pixelFormat=metal.pixelFormat;
    self.pipeline=[device newRenderPipelineStateWithDescriptor:pd error:&err];
    if(!self.pipeline)NSLog(@"Metal pipeline %@",err);
    return self.pipeline && self.queue;
}
- (void)updateTrackingAreas {
    [super updateTrackingAreas];
    if(self.tracking)[self removeTrackingArea:self.tracking];
    self.tracking=[[NSTrackingArea alloc] initWithRect:NSZeroRect options:NSTrackingMouseMoved|NSTrackingInVisibleRect|NSTrackingActiveInKeyWindow owner:self userInfo:nil];
    [self addTrackingArea:self.tracking];
}
- (BOOL)suspended {
    NSWindow *window=self.window;
    return !window.visible||window.miniaturized||!(window.occlusionState&NSWindowOcclusionStateVisible);
}
- (void)layout {
    [super layout];
    [self updateDrawable];
}
- (void)updateDrawable {
    if (!self.metal) return;
    NSSize sz=[self convertSizeToBacking:self.bounds.size];
    if(sz.width<1||sz.height<1)return;
    CGFloat scale=self.window.backingScaleFactor ?: 1;
    if(_backingScale!=scale||!NSEqualSizes(_drawableSize,sz)){
        _backingScale=scale;
        _drawableSize=sz;
        self.metal.contentsScale=scale;
        self.metal.drawableSize=sz;
        _submitted=NO;
    }
    [self drawFrame];
}
- (void)drawFrame {
    if(_submitted||!self.last||self.suspended)return;
    [self submitFrame];
}
- (void)submitFrame {
    id<CAMetalDrawable> out=[self.metal nextDrawable];
    if(out)[self renderTo:out.texture drawable:out];
    // A drawable can be missing or skipped even when the CPU surface is
    // valid. A static scene may never send another generation to retry it.
    if(!self.reader.firstFrame&&!_retryScheduled){
        _retryScheduled=YES;
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW,250*NSEC_PER_MSEC),dispatch_get_main_queue(),^{
            self->_retryScheduled=NO;
            Reader *reader=self.reader;
            if(reader&&!reader.firstFrame&&!atomic_load(&reader->_engine.stopping)){
                self->_submitted=NO;
                [self drawFrame];
            }
        });
    }
}
- (void)renderTo:(id<MTLTexture>)target drawable:(id<CAMetalDrawable>)out {
    MTLRenderPassDescriptor *pass=MTLRenderPassDescriptor.renderPassDescriptor;
    pass.colorAttachments[0].texture=target;
    pass.colorAttachments[0].loadAction=MTLLoadActionClear;
    pass.colorAttachments[0].storeAction=MTLStoreActionStore;
    pass.colorAttachments[0].clearColor=MTLClearColorMake(0.02,0.023,0.03,1);
    id<MTLCommandBuffer> cb=[self.queue commandBuffer];
    id<MTLRenderCommandEncoder> enc=[cb renderCommandEncoderWithDescriptor:pass];
    if(!enc)return;
    NSRect box=fitted(NSMakeSize(target.width,target.height),self.aspect);
    [enc setViewport:(MTLViewport){box.origin.x,box.origin.y,box.size.width,box.size.height,0,1}];
    [enc setRenderPipelineState:self.pipeline];
    [enc setFragmentTexture:self.last atIndex:0];
    [enc drawPrimitives:MTLPrimitiveTypeTriangleStrip vertexStart:0 vertexCount:4];
    [enc endEncoding];
    if(out){
        [self.reader observeDrawable:out];
        [cb presentDrawable:out];
    }
    _fence[_slot]=cb;
    [cb commit];
    _submitted=YES;
#ifdef HOST_TEST
    _drawn++;
#endif
}
- (void)present:(ShinkiEmuFrameSurface)frame {
    ShinkiEmuSurfaceInfo info=frame.info;
    uint32_t w=info.raster.width,h=info.raster.height;
    double aspect=info.logical.width&&info.logical.height?(double)info.logical.width/info.logical.height:(double)w/h;
    MTLPixelFormat type=info.pixel_format==ShinkiEmuPIXEL_RGBA8?MTLPixelFormatRGBA8Unorm:MTLPixelFormatBGRA8Unorm;
    id<MTLDevice> device=self.metal.device;
    NSUInteger alignment=MAX(1,[device minimumLinearTextureAlignmentForPixelFormat:type]);
    NSUInteger pitch=((w*4+alignment-1)/alignment)*alignment;
    NSUInteger bytes=pitch*h;
    const unsigned char *src=frame.cpu.pixels.data;
#ifdef HOST_TEST
    double now=CACurrentMediaTime();
    if(!_sampleStart)_sampleStart=now;
    if(now-_sampleStart>=5){
        fprintf(stderr,"stats duration=%.3f received=%llu draws=%llu same=%llu uploads=%llu visible=%d\n",
            now-_sampleStart,_received,_drawn,_reused,_bytes,!!(self.window.occlusionState&NSWindowOcclusionStateVisible));
        _sampleStart=now;
        _received=_drawn=_reused=_bytes=0;
    }
    _received++;
#endif
    // New generations may still carry identical pixels while a scene is idle.
    // Comparing shared storage costs one read and avoids a new drawable, copy
    // and GPU submission. Input always uses the latest equivalent identity.
    NSUInteger unchanged=0;
    if(self.last&&self.last.width==w&&self.last.height==h&&self.last.pixelFormat==type&&
       _storage[_slot].length==bytes&&self.displayed.output_epoch==frame.identity.output_epoch)
        unchanged=matchingRows(_storage[_slot].contents,pitch,src,info.stride,w*4,h);
    if(unchanged==h){
        if(self.aspect!=aspect){
            self.aspect=aspect;
            _submitted=NO;
            [self.reader noteActivity];
        }
        self.displayed=frame.identity;
        [self drawFrame];
#ifdef HOST_TEST
        _reused++;
#endif
        return;
    }
    self.aspect=aspect;
    NSUInteger freeSlot=_slot;
    if(_fence[_slot]&&_fence[_slot].status<MTLCommandBufferStatusCompleted)freeSlot=1-_slot;
    if(_fence[freeSlot]&&_fence[freeSlot].status<MTLCommandBufferStatusCompleted)
        [_fence[freeSlot] waitUntilCompleted];
    _fence[freeSlot]=nil;
    id<MTLTexture> tex=_textures[freeSlot];
    if(!tex||tex.width!=w||tex.height!=h||tex.pixelFormat!=type){
        MTLTextureDescriptor *d=[MTLTextureDescriptor texture2DDescriptorWithPixelFormat:type width:w height:h mipmapped:NO];
        d.storageMode=MTLStorageModeShared;
        d.usage=MTLTextureUsageShaderRead;
        id<MTLBuffer> store=[device newBufferWithLength:bytes options:MTLResourceStorageModeShared];
        tex=[store newTextureWithDescriptor:d offset:0 bytesPerRow:pitch];
        if(!tex){fprintf(stderr,"Metal buffer unavailable\n");[self.reader stop];self.reader.status=3;return;}
        _storage[freeSlot]=store;
        _textures[freeSlot]=tex;
        unchanged=0;
    }
    // Only the compared slot has that unchanged prefix. An alternate slot
    // may contain an unrelated frame even if its format and size match.
    if(freeSlot!=_slot)unchanged=0;
    unsigned char *dst=_storage[freeSlot].contents;
    if(pitch==info.stride)memcpy(dst+unchanged*pitch,src+unchanged*pitch,(h-unchanged)*pitch);
    else for(NSUInteger y=unchanged;y<h;y++)memcpy(dst+y*pitch,src+y*info.stride,w*4);
#ifdef HOST_TEST
    _bytes+=(pitch==info.stride?pitch:w*4)*(h-unchanged);
#endif
    _slot=freeSlot;
    if(!self.last)[self updateDrawable];
    self.last=tex;
    self.displayed=frame.identity;
    _submitted=NO;
    [self drawFrame];
    [self.reader noteActivity];
}
- (void)signalWindow {
    Reader *reader=self.reader;
    if(!reader)return;
    NSSize s=[self convertSizeToBacking:self.bounds.size];
    BOOL suspended=self.suspended;
    atomic_store(&reader->_background,suspended);
    if(suspended)_submitted=NO;
    else [self updateDrawable];
    ShinkiEmuInputEvent in={.kind=ShinkiEmuINPUT_WINDOW,.window={MAX(1,s.width),MAX(1,s.height),self.window.backingScaleFactor?:1,self.window.keyWindow,suspended}};
    [reader queueEvent:in physical:nil logical:nil];
}
- (void)pointer:(NSPoint)p button:(int)b pressed:(BOOL)pressed {
    if(!self.last)return;
    NSRect rect=fitted(self.bounds.size,self.aspect);
    if(!NSPointInRect(p,rect)&&(!b||pressed))return;
    double x=fmin(self.last.width-1,fmax(0,(p.x-rect.origin.x)/rect.size.width*self.last.width));
    double y=fmin(self.last.height-1,fmax(0,(p.y-rect.origin.y)/rect.size.height*self.last.height));
    ShinkiEmuInputEvent ev={.kind=b?ShinkiEmuINPUT_POINTER_BUTTON:ShinkiEmuINPUT_POINTER_MOVE,.pressed=pressed,.button=b,.x=x,.y=y,.displayed=self.displayed};
    [self.reader queueEvent:ev physical:nil logical:nil];
}
- (void)mouseMoved:(NSEvent*)e { [self pointer:[self convertPoint:e.locationInWindow fromView:nil] button:0 pressed:NO]; }
- (void)mouseDragged:(NSEvent*)e { [self mouseMoved:e]; }
- (void)mouseDown:(NSEvent*)e { [self mouseMoved:e]; [self pointer:[self convertPoint:e.locationInWindow fromView:nil] button:1 pressed:YES]; }
- (void)mouseUp:(NSEvent*)e { [self pointer:[self convertPoint:e.locationInWindow fromView:nil] button:1 pressed:NO]; }
- (void)rightMouseDown:(NSEvent*)e { [self pointer:[self convertPoint:e.locationInWindow fromView:nil] button:2 pressed:YES]; }
- (void)rightMouseUp:(NSEvent*)e { [self pointer:[self convertPoint:e.locationInWindow fromView:nil] button:2 pressed:NO]; }
- (void)scrollWheel:(NSEvent*)e {
    ShinkiEmuInputEvent ev={.kind=ShinkiEmuINPUT_WHEEL,.x=e.deltaX,.y=e.deltaY,.displayed=self.displayed};
    [self.reader queueEvent:ev physical:nil logical:nil];
}
- (void)key:(NSString*)name down:(BOOL)down repeating:(BOOL)repeat {
    if(!name.length)return;
    NSString *logical=[name isEqual:@"Space"]?@" ":name;
    if([name hasPrefix:@"Key"]&&name.length==4)logical=[name substringFromIndex:3].lowercaseString;
    if([name hasPrefix:@"Control"])logical=@"Control";
    ShinkiEmuInputEvent ev={.kind=ShinkiEmuINPUT_KEY,.pressed=down,.repeat=repeat,.displayed=self.displayed};
    [self.reader queueEvent:ev physical:name logical:logical];
}
- (NSString*)code:(NSEvent*)e {
    NSDictionary *names=@{@36:@"Enter",@76:@"Enter",@49:@"Space",@53:@"Escape",@51:@"Backspace",@48:@"Tab",@123:@"ArrowLeft",@124:@"ArrowRight",@125:@"ArrowDown",@126:@"ArrowUp",@116:@"PageUp",@121:@"PageDown",@115:@"Home",@119:@"End",@122:@"F1",@120:@"F2",@99:@"F3",@118:@"F4",@96:@"F5",@97:@"F6",@98:@"F7",@100:@"F8",@101:@"F9",@109:@"F10",@103:@"F11",@111:@"F12"};
    NSString *name=names[@(e.keyCode)];
    if(name)return name;
    NSString *ch=e.charactersIgnoringModifiers.uppercaseString;
    if(ch.length==1&&[ch characterAtIndex:0]>='A'&&[ch characterAtIndex:0]<='Z')return [@"Key" stringByAppendingString:ch];
    return nil;
}
- (void)keyDown:(NSEvent*)e { if(!(e.modifierFlags&NSEventModifierFlagCommand))[self key:[self code:e] down:YES repeating:e.isARepeat]; }
- (void)keyUp:(NSEvent*)e { [self key:[self code:e] down:NO repeating:NO]; }
- (void)flagsChanged:(NSEvent*)e {
    BOOL down=(e.modifierFlags&NSEventModifierFlagControl)!=0;
    if(self.controlHeld!=down){self.controlHeld=down;[self key:@"ControlLeft" down:down repeating:NO];}
}
@end

static ShinkiEmuStatus onWindow(void *ctx,const ShinkiEmuWindowRequest *q,ShinkiEmuWindowResult *r,ShinkiEmuError *error) {
    Reader *app=(__bridge Reader*)ctx;
    if(atomic_load(&app->_engine.stopping))return ShinkiEmuCANCELLED;
    __block int code=0;
    @autoreleasepool {
        dispatch_sync(dispatch_get_main_queue(),^{
            NSWindow *w=app.window;
            if(atomic_load(&app->_engine.stopping)){code=ShinkiEmuCANCELLED;return;}
            switch(q->kind){
                case ShinkiEmuWINDOW_TITLE:case ShinkiEmuWINDOW_ICON:break;
                case ShinkiEmuWINDOW_FULLSCREEN:
                    if(q->flags>1){code=ShinkiEmuUNSUPPORTED;return;}
                    if(!!(w.styleMask&NSWindowStyleMaskFullScreen)!=!!q->flags)[w toggleFullScreen:nil];
                    break;
                case ShinkiEmuWINDOW_MODAL:{
                    if(q->button_count>16||q->button_count<1||!q->buttons||app.test){code=ShinkiEmuUNSUPPORTED;return;}
                    NSAlert *a=[NSAlert new];a.messageText=stringOf(q->caption);a.informativeText=stringOf(q->text);
                    for(size_t n=0;n<q->button_count;n++)[a addButtonWithTitle:stringOf(q->buttons[n].label)];
                    NSTextField *field=nil;
                    if(q->flags&ShinkiEmuMODAL_TEXT_INPUT){
                        if(!r->input.data||r->input.capacity<65536){code=ShinkiEmuCAPACITY;return;}
                        field=[[NSTextField alloc] initWithFrame:NSMakeRect(0,0,290,24)];
                        field.stringValue=stringOf(q->initial_text);a.accessoryView=field;
                    }
                    app.modal=a;
                    NSInteger sel=[a runModal]-NSAlertFirstButtonReturn;
                    app.modal=nil;
                    if(sel<0||sel>=q->button_count){code=ShinkiEmuCANCELLED;return;}
                    r->selected_button=q->buttons[sel].id;
                    if(field){
                        NSData *d=[field.stringValue dataUsingEncoding:NSUTF8StringEncoding];
                        if(d.length>r->input.capacity){code=ShinkiEmuCAPACITY;return;}
                        if(d.length)memcpy(r->input.data,d.bytes,d.length);
                        r->input.len=d.length;
                    }
                    r->valid_fields=ShinkiEmuWINDOW_RESULT_MODAL;
                    return;
                }
                case ShinkiEmuWINDOW_SIZE:{
                    CGFloat scale=w.backingScaleFactor?:1;
                    if(q->width&&q->height&&q->width/scale<=w.screen.visibleFrame.size.width&&q->height/scale<=w.screen.visibleFrame.size.height)
                        [w setContentSize:NSMakeSize(q->width/scale,q->height/scale)];
                    break;
                }
                case ShinkiEmuWINDOW_VISIBILITY:if(q->flags)[w orderFront:nil];else [w orderOut:nil];break;
                case ShinkiEmuWINDOW_MINIMIZED:if(q->flags)[w miniaturize:nil];else [w deminiaturize:nil];break;
                case ShinkiEmuWINDOW_POINTER:
                    if(q->flags&ShinkiEmuPOINTER_SET_VISIBILITY)[NSCursor setHiddenUntilMouseMoves:!(q->flags&ShinkiEmuPOINTER_VISIBLE)];
                    break;
                case ShinkiEmuWINDOW_QUERY_STATE:break;
                default:code=ShinkiEmuUNSUPPORTED;return;
            }
            NSSize size=[app.view convertSizeToBacking:app.view.bounds.size];
            r->valid_fields=ShinkiEmuWINDOW_RESULT_SIZE|ShinkiEmuWINDOW_RESULT_MODE|ShinkiEmuWINDOW_RESULT_VISIBILITY|ShinkiEmuWINDOW_RESULT_MINIMIZED;
            r->fullscreen=(w.styleMask & NSWindowStyleMaskFullScreen)!=0;
            r->width=size.width;r->height=size.height;r->visible=w.visible;r->minimized=w.miniaturized;
        });
    }
    return code;
}

@implementation Reader
- (instancetype)init {
    if((self=[super init])){
        _activity=[NSCondition new];
        _events=[NSMutableArray new];
    }
    return self;
}
- (BOOL)firstFrame { return atomic_load(&_firstFrame); }
- (void)observeDrawable:(id<MTLDrawable>)drawable {
    if(self.firstFrame)return;
    __weak Reader *weakReader=self;
    [drawable addPresentedHandler:^(id<MTLDrawable> shown){
        // A scheduled command or a skipped drawable is not a displayed frame.
        Reader *reader=weakReader;
        if(!reader||!(shown.presentedTime>0)||atomic_load(&reader->_engine.stopping)||
           atomic_exchange(&reader->_firstFrame,true))return;
        dispatch_async(dispatch_get_main_queue(),^{
            if(atomic_load(&reader->_engine.stopping))return;
            fprintf(stderr,"first-frame %lux%lu\n",reader.view.last.width,reader.view.last.height);
            [reader.loadLabel removeFromSuperview];
            reader.window.title=reader.label;
            [reader.view signalWindow];
            if(reader.test)[reader testSequence];
        });
    }];
}
- (void)noteActivity {
    [_activity lock];
    _activeUntil=CACurrentMediaTime()+1;
    [_activity signal];
    [_activity unlock];
}
- (void)queueEvent:(ShinkiEmuInputEvent)input physical:(NSString*)physical logical:(NSString*)logical {
    if(atomic_load(&_engine.stopping))return;
    [_activity lock];
    BOOL move=input.kind==ShinkiEmuINPUT_POINTER_MOVE;
    if(move&&[self.events.lastObject[3] boolValue])[self.events removeLastObject];
    if(!move||self.events.count<=1024){
        [self.events addObject:@[[NSData dataWithBytes:&input length:sizeof input],physical?:@"",logical?:@"",@(move)]];
        [_activity signal];
    }
    [_activity unlock];
}
- (int)deliver {
    NSArray *batch=nil;
    [_activity lock];
    if(self.events.count){
        batch=self.events.copy;
        [self.events removeAllObjects];
        _activeUntil=CACurrentMediaTime()+1;
    }
    [_activity unlock];
    for(NSArray *item in batch){
        ShinkiEmuInputEvent ev;
        [item[0] getBytes:&ev length:sizeof ev];
        ev.physical_key=span([item[1] UTF8String]);ev.logical_key=span([item[2] UTF8String]);
        if(sendInput(&_engine,&ev))return -1;
    }
    return 0;
}
- (void)stop {
    if(self.done)return;
    atomic_store(&_engine.stopping,true);
    [self noteActivity];
    if(self.modal)[NSApp abortModal];
    self.window.title=@"正在结束游戏…";
}
- (void)userStop {
    if(!self.firstFrame&&!atomic_load(&_engine.stopping))self.status=PlayerCancelled;
    [self stop];
}
- (int)exitStatusForFailure:(BOOL)failed {
    if(self.status==PlayerCancelled)return PlayerCancelled;
    if(!self.firstFrame)return PlayerNoFrame;
    return failed?1:self.status;
}
- (BOOL)windowShouldClose:(NSWindow*)sender { [self userStop];return self.done; }
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication*)sender {
    if(self.done)return self.status?NSTerminateCancel:NSTerminateNow;
    self.quitting=YES;
    [self userStop];
    return NSTerminateLater;
}
- (void)windowDidResize:(NSNotification*)n {[self.view signalWindow];}
- (void)windowDidChangeBackingProperties:(NSNotification*)n {[self.view signalWindow];}
- (void)windowDidChangeOcclusionState:(NSNotification*)n {[self.view signalWindow];}
- (void)windowDidMiniaturize:(NSNotification*)n {[self.view signalWindow];}
- (void)windowDidDeminiaturize:(NSNotification*)n {[self.view signalWindow];}
- (void)windowDidBecomeKey:(NSNotification*)n {[self.view signalWindow];}
- (void)windowDidResignKey:(NSNotification*)n {
    if(self.view.controlHeld){self.view.controlHeld=NO;[self.view key:@"ControlLeft" down:NO repeating:NO];}
    [self.view signalWindow];
}
- (void)tap:(NSString*)key {
    [self.view key:key down:YES repeating:NO];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW,70*NSEC_PER_MSEC),dispatch_get_main_queue(),^{
        [self.view key:key down:NO repeating:NO];
    });
}
- (void)menuKey:(NSMenuItem*)item {[self tap:item.representedObject];}
// The core runs its own clock. Slow only host polling after one quiet second.
// Input, new pixels, window changes and cancellation wake the longer wait.
- (void)waitForFrame:(BOOL)got since:(double)cycle {
    [_activity lock];
    BOOL hidden=atomic_load(&_background);
    if(hidden||(got&&CACurrentMediaTime()>=_activeUntil)){
        if(!self.events.count&&!atomic_load(&_engine.stopping))
            [_activity waitUntilDate:[NSDate dateWithTimeIntervalSinceNow:hidden?0.12:1.0/30]];
        [_activity unlock];
    }else{
        [_activity unlock];
        // Include input delivery and the frame query in the active frame budget.
        double remaining=1.0/60-(CACurrentMediaTime()-cycle);
        if(remaining>0)[NSThread sleepForTimeInterval:remaining];
    }
}
- (int)pollFrame:(ShinkiEmuFrameSurface *)frame started:(BOOL)got {
    // Acquire the first frame even if already hidden, preserving startup and
    // timeout behavior. Subsequently only observe session state until visible.
    return getFrame(&_engine,got&&atomic_load(&_background)?NULL:frame);
}
- (void)worker {
    @autoreleasepool{
        int err=prepare(&_engine,self.library.fileSystemRepresentation,self.game.fileSystemRepresentation);
        if(!err&&!atomic_load(&_engine.stopping))err=startSession(&_engine,self.game.fileSystemRepresentation,onWindow,(__bridge void*)self);
        double began=CACurrentMediaTime();
        BOOL got=NO;
        while(!err&&!atomic_load(&_engine.stopping)){
            @autoreleasepool{
                double cycle=CACurrentMediaTime();
                err=[self deliver];
                if(err)break;
                if(!atomic_load(&_pendingFrame)){
                    ShinkiEmuFrameSurface f={0};
                    int status=[self pollFrame:&f started:got];
                    if(status==2)break;
                    if(status<0){err=1;break;}
                    if(status==1){
                        got=YES;
                        atomic_store(&_pendingFrame,true);
                        dispatch_async(dispatch_get_main_queue(),^{
                            ShinkiEmuFrameSurface lease=f;
                            if(!atomic_load(&self->_engine.stopping))[self.view present:lease];
                            releaseFrame(&lease);
                            atomic_store(&self->_pendingFrame,false);
                        });
                    }
                }
                if(!self.firstFrame){
                    double now=CACurrentMediaTime();
                    if(got&&atomic_load(&_background))began=now;
                    else if(now-began>45){err=1;break;}
                }
                [self waitForFrame:got since:cycle];
            }
        }
        BOOL failed=err&&!atomic_load(&_engine.stopping);
        if(finishSession(&_engine))failed=YES;
        NSString *message=[[NSString alloc] initWithBytes:_engine.error.message length:MIN(_engine.error.message_len,512) encoding:NSUTF8StringEncoding];
        dispatch_async(dispatch_get_main_queue(),^{
            self.done=YES;
            self.status=[self exitStatusForFailure:failed];
            if(self.status&&self.status!=PlayerCancelled){
                fprintf(stderr,"session-error %s\n",message.UTF8String?:"");
                if(!self.test&&!self.quitting){
                    NSAlert *a=[NSAlert new];
                    a.messageText=self.firstFrame?@"无法继续本次游戏":@"无法启动游戏";
                    a.informativeText=message.length?message:(self.firstFrame?@"内核运行时出错，请检查游戏资源和版本。":@"播放器未能显示第一帧，请检查游戏资源和版本。");
                    [a runModal];
                }
            }
            [self.window orderOut:nil];
            if(self.status){
                // Let main return the nonzero status even on a deferred Cmd-Q.
                if(self.quitting)[NSApp replyToApplicationShouldTerminate:NO];
                [NSApp stop:nil];
                [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint
                        modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:NO];
            }else if(self.quitting)[NSApp replyToApplicationShouldTerminate:YES];else [NSApp terminate:nil];
        });
    }
}
- (void)setupMenu {
    NSMenu *bar=[NSMenu new];
    NSMenuItem *appItem=[bar addItemWithTitle:@"" action:nil keyEquivalent:@""];
    NSMenu *menu=[[NSMenu alloc] initWithTitle:@"Komorebi"];
    appItem.submenu=menu;
    [menu addItemWithTitle:@"隐藏游戏" action:@selector(hide:) keyEquivalent:@"h"];
    [menu addItemWithTitle:@"退出游戏" action:@selector(terminate:) keyEquivalent:@"q"];
    NSMenuItem *game=[bar addItemWithTitle:@"" action:nil keyEquivalent:@""];
    NSMenu *actions=[[NSMenu alloc] initWithTitle:@"游戏"];game.submenu=actions;
    for(NSArray *row in @[@[@"推进对话",@"Enter",@"\r"],@[@"快速存档（F4）",@"F4",@"s"],@[@"快速读档（F5）",@"F5",@"o"]]){
        NSMenuItem *item=[actions addItemWithTitle:row[0] action:@selector(menuKey:) keyEquivalent:row[2]];
        item.target=self;item.representedObject=row[1];
    }
    [actions addItem:NSMenuItem.separatorItem];
    NSMenuItem *full=[actions addItemWithTitle:@"切换全屏" action:@selector(toggleFullScreen:) keyEquivalent:@"f"];
    full.keyEquivalentModifierMask=NSEventModifierFlagCommand|NSEventModifierFlagControl;
    [actions addItemWithTitle:@"最小化" action:@selector(performMiniaturize:) keyEquivalent:@"m"];
    [actions addItemWithTitle:@"关闭游戏窗口" action:@selector(performClose:) keyEquivalent:@"w"];
    NSApp.mainMenu=bar;
}
- (void)applicationDidFinishLaunching:(NSNotification*)n {
    [self setupMenu];
    NSRect screen=NSScreen.mainScreen.visibleFrame;
    double width=floor(MIN(1280,MIN(screen.size.width*.89,(screen.size.height-80)*16/9)));
    NSRect rect=NSMakeRect(0,0,width,width*9/16);
    self.window=[[NSWindow alloc] initWithContentRect:rect styleMask:NSWindowStyleMaskTitled|NSWindowStyleMaskClosable|NSWindowStyleMaskMiniaturizable|NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
    self.window.releasedWhenClosed=NO;
    self.window.collectionBehavior=NSWindowCollectionBehaviorFullScreenPrimary;
    self.window.contentMinSize=NSMakeSize(480,270);
    self.window.title=[self.label stringByAppendingString:@" · 准备中"];
    self.window.backgroundColor=[NSColor colorWithWhite:.08 alpha:1];
    self.view=[[Canvas alloc] initWithFrame:rect];self.view.reader=self;
    if(![self.view configure]){fprintf(stderr,"Metal unavailable\n");exit(PlayerNoFrame);}
    self.window.contentView=self.view;
    self.loadLabel=[NSTextField labelWithString:@"正在打开游戏…"];
    self.loadLabel.textColor=NSColor.whiteColor;
    [self.loadLabel sizeToFit];
    [self.loadLabel setFrameOrigin:NSMakePoint((width-self.loadLabel.frame.size.width)/2,rect.size.height/2)];
    [self.view addSubview:self.loadLabel];
    self.window.delegate=self;
    self.window.acceptsMouseMovedEvents=YES;
    [self.window center];
    [self.window makeKeyAndOrderFront:nil];
    [self.window makeFirstResponder:self.view];
    [NSApp activate];
    [NSThread detachNewThreadSelector:@selector(worker) toTarget:self withObject:nil];
}
#if defined(HOST_TEST) && defined(HOST_SCENARIO)
#include HOST_SCENARIO
#else
- (void)testSequence {}
#endif
@end

int main(int argc,char **argv){
    @autoreleasepool {
        if(argc<4)return 2;
        if(argc==4 && !strcmp(argv[1],"--probe")){
            Engine probeEngine={0};
            int code=prepare(&probeEngine,argv[2],argv[3]);
            if(finishSession(&probeEngine))return 1;
            return code?(probeEngine.noMatch?3:1):0;
        }
        Reader *r=[Reader new];
        r.library=[NSString stringWithUTF8String:argv[1]];
        r.game=[NSString stringWithUTF8String:argv[2]];
        r.label=[NSString stringWithUTF8String:argv[3]];
#ifdef HOST_TEST
        if(argc>=5)r.test=[NSString stringWithUTF8String:argv[4]];
        if(argc>=6)r->_engine.scale=atoi(argv[5]);
#else
        if(argc>=5)r->_engine.scale=atoi(argv[4]);
        if(argc>=6)r->_engine.archive=argv[5];
        if(argc>=7)r->_engine.extra=argv[6];
#endif
        [NSApplication sharedApplication];
        NSApp.delegate=r;
        [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
        [NSApp run];
        return [r exitStatusForFailure:NO];
    }
}
