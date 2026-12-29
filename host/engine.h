#pragma once
#include "shinki_emu.h"
#include <stdatomic.h>

typedef struct {
    const ShinkiEmuCoreApi *api;
    const ShinkiEmuCpuFrameV1 *frames;
    const ShinkiEmuModuleOwnerApi *owners;
    ShinkiEmuModuleOwner owner;
    ShinkiEmuOpenResult session;
    ShinkiEmuFrameIdentity last;
    ShinkiEmuError error;
    atomic_bool stopping;
    int scale;
    int noMatch;
    const char *archive;
    const char *extra;
    char family[96], format[128];
} Engine;
typedef ShinkiEmuStatus (*WindowRequest)(void *,const ShinkiEmuWindowRequest *,ShinkiEmuWindowResult *,ShinkiEmuError *);
ShinkiEmuBytes span(const char *);
int prepare(Engine *, const char *library, const char *game);
int startSession(Engine *, const char *game, WindowRequest, void *);
// A null surface polls session state without acquiring or consuming a frame.
int getFrame(Engine *, ShinkiEmuFrameSurface *);
int sendInput(Engine *, ShinkiEmuInputEvent *);
int finishSession(Engine *);
void releaseFrame(ShinkiEmuFrameSurface *);
