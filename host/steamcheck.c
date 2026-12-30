// One-shot local diagnostic. The caller must pass a trusted game directory,
// SteamAppId and a redirected stdout. There are no command-line arguments.
// The loader checks location and bitness, not the publisher or entitlement.
// No SDK headers, import libraries, client launch, fallback IDs or raw errors.
#define WIN32_LEAN_AND_MEAN
#define _WIN32_WINNT 0x0602
#include <windows.h>
#include <stdbool.h>
#include <stdint.h>

#ifdef _WIN64
static const WCHAR dll_name[] = L"steam_api64.dll";
#else
static const WCHAR dll_name[] = L"steam_api.dll";
#endif

typedef enum { UNKNOWN, NO, YES } Answer;
typedef struct {
    Answer running, initialized, app_match, logged_on, subscribed;
} Report;

// Windows C ABI. Steamworks bool is one byte, unlike Win32 BOOL.
typedef char ErrorText[1024];
typedef int      (__cdecl *InitFlat)(ErrorText *);
typedef bool     (__cdecl *Flag)(void);
typedef void     (__cdecl *Shutdown)(void);
typedef void    *(__cdecl *Accessor)(void);
typedef uint32_t (__cdecl *GetAppID)(void *);
typedef bool     (__cdecl *LoggedOn)(void *);
typedef bool     (__cdecl *Subscribed)(void *, uint32_t);

static bool no_arguments(void) {
    const WCHAR *p = GetCommandLineW();
    if (!p || *p <= L' ') return false;
    if (*p == L'"') {
        ++p;
        if (*p == L'"') return false;
        while (*p && *p != L'"') ++p;
        if (!*p) return false;
        ++p;
    } else {
        while (*p > L' ' && *p != L'"') ++p;
    }
    while (*p == L' ' || *p == L'\t') ++p;
    return !*p;
}

static uint32_t expected_app(void) {
    WCHAR digits[11];
    DWORD n = GetEnvironmentVariableW(L"SteamAppId", digits, ARRAYSIZE(digits));
    if (!n || n >= ARRAYSIZE(digits) || digits[0] == L'0') return 0;
    uint32_t id = 0;
    for (DWORD i = 0; i < n; ++i) {
        uint32_t digit = digits[i] - L'0';
        if (digit > 9 || id > (UINT32_MAX - digit) / 10) return 0;
        id = id * 10 + digit;
    }
    return id;
}

static HMODULE local_api(void) {
    // Use the original local API DLL. No temporary copy in the prefix and
    // no search relative to the process image, PATH, or working directory.
    static WCHAR path[32768];
    DWORD n = GetEnvironmentVariableW(L"KOMOREBI_STEAM_API_DIR", path, ARRAYSIZE(path));
    if (n < 4 || n >= ARRAYSIZE(path) - ARRAYSIZE(dll_name) ||
        (path[0] != L'Z' && path[0] != L'C') || path[1] != L':' || path[2] != L'\\')
        return NULL;
    for (DWORD i = 3; i < n; ++i) {
        if (path[i] == L':' || path[i] == L'/' || path[i] == L'"') return NULL;
        if (path[i - 1] == L'\\' && (path[i] == L'\\' ||
            (path[i] == L'.' && (path[i + 1] == L'\\' || !path[i + 1] ||
             (path[i + 1] == L'.' && (path[i + 2] == L'\\' || !path[i + 2])))))) return NULL;
    }
    path[n++] = L'\\';
    for (size_t i = 0; i < ARRAYSIZE(dll_name); ++i) path[n + i] = dll_name[i];

    DWORD attr = GetFileAttributesW(path);
    if (attr == INVALID_FILE_ATTRIBUTES ||
        (attr & (FILE_ATTRIBUTE_DIRECTORY | FILE_ATTRIBUTE_REPARSE_POINT))) return NULL;
    return LoadLibraryExW(path, NULL, LOAD_LIBRARY_SEARCH_SYSTEM32);
}

// Steamworks 1.37–1.39: steam_api_flat.h takes intptr_t for the instance.
// steam_api_internal.h specifies the interface versions and the existing
// session handles. Both handles are signed 32-bit values on Win32 and Win64.
typedef int32_t  (__cdecl *CurrentHandle)(void);
typedef void    *(__cdecl *CreateInterface)(const char *);
typedef void    *(__cdecl *SessionInterface)(intptr_t, int32_t, int32_t, const char *);
typedef void    *(__cdecl *PipeInterface)(intptr_t, int32_t, const char *);
typedef uint32_t (__cdecl *LegacyAppID)(intptr_t);
typedef bool     (__cdecl *LegacyLoggedOn)(intptr_t);
typedef bool     (__cdecl *LegacySubscribed)(intptr_t, uint32_t);

#define API(type, name) ((type)GetProcAddress(lib, "SteamAPI_" #name))
static const char *check_legacy(HMODULE lib, uint32_t expected, Report *r) {
    // Identify the SteamUtils008 generation by export presence only. The
    // first symbol appeared in 1.37, the second in 1.40. Neither is called.
    if (!GetProcAddress(lib, "SteamAPI_ISteamUtils_IsSteamInBigPictureMode") ||
         GetProcAddress(lib, "SteamAPI_ISteamUtils_IsVRHeadsetStreamingEnabled"))
        return "missing_version";

    Flag init = API(Flag, Init);
    Flag running = API(Flag, IsSteamRunning);
    Shutdown shutdown = API(Shutdown, Shutdown);
    CurrentHandle current_user = API(CurrentHandle, GetHSteamUser);
    CurrentHandle current_pipe = API(CurrentHandle, GetHSteamPipe);
    CreateInterface create = (CreateInterface)GetProcAddress(lib, "SteamInternal_CreateInterface");
    SessionInterface user = API(SessionInterface, ISteamClient_GetISteamUser);
    PipeInterface utils = API(PipeInterface, ISteamClient_GetISteamUtils);
    SessionInterface apps = API(SessionInterface, ISteamClient_GetISteamApps);
    LegacyAppID app_id = API(LegacyAppID, ISteamUtils_GetAppID);
    LegacyLoggedOn logged_on = API(LegacyLoggedOn, ISteamUser_BLoggedOn);
    LegacySubscribed subscribed = API(LegacySubscribed, ISteamApps_BIsSubscribedApp);
    if (!init || !running || !shutdown || !current_user || !current_pipe || !create ||
        !user || !utils || !apps || !app_id || !logged_on || !subscribed)
        return "missing_export";

    r->initialized = init() ? YES : NO;
    if (r->initialized != YES) return "init_failed";
    r->running = running() ? YES : NO;
    const char *reason = "interface_unavailable";
    int32_t session = current_user();
    int32_t pipe = current_pipe();
    if (!session || !pipe) goto done;
    void *client = create("SteamClient017");
    if (!client) goto done;
    void *u = utils((intptr_t)client, pipe, "SteamUtils008");
    if (!u) goto done;
    r->app_match = app_id((intptr_t)u) == expected ? YES : NO;
    if (r->app_match != YES) {
        reason = "app_mismatch";
        goto done;
    }
    void *who = user((intptr_t)client, session, pipe, "SteamUser019");
    if (!who) goto done;
    r->logged_on = logged_on((intptr_t)who) ? YES : NO;
    if (r->logged_on != YES) {
        reason = "not_logged_on";
        goto done;
    }
    void *a = apps((intptr_t)client, session, pipe, "STEAMAPPS_INTERFACE_VERSION008");
    if (!a) goto done;
    r->subscribed = subscribed((intptr_t)a, expected) ? YES : NO;
    reason = r->running != YES ? "not_running" :
             r->subscribed == YES ? "verified" : "not_subscribed";
done:
    shutdown();
    return reason;
}

static const char *check(HMODULE lib, uint32_t expected, Report *r) {
    Accessor utils = API(Accessor, SteamUtils_v010);
    Accessor user = API(Accessor, SteamUser_v023);
    Accessor apps = API(Accessor, SteamApps_v008);
    if (!utils && !user && !apps) return check_legacy(lib, expected, r);
    if (!utils || !user || !apps) return "missing_version";

    Flag running = API(Flag, IsSteamRunning);
    InitFlat flat = API(InitFlat, InitFlat);
    Flag safe = API(Flag, InitSafe);
    Shutdown shutdown = API(Shutdown, Shutdown);
    GetAppID app_id = API(GetAppID, ISteamUtils_GetAppID);
    LoggedOn logged_on = API(LoggedOn, ISteamUser_BLoggedOn);
    Subscribed subscribed = API(Subscribed, ISteamApps_BIsSubscribedApp);
#undef API
    if (!running || (!flat && !safe) || !shutdown || !app_id || !logged_on || !subscribed)
        return "missing_export";

    r->running = running() ? YES : NO;
    // Never retry a failed initialization using a different API.
    ErrorText error;
    int status = flat ? flat(&error) : (safe() ? 0 : 1);
    SecureZeroMemory(error, sizeof(error));
    r->initialized = status == 0 ? YES : NO;
    if (status == 2) return "no_client";
    if (status == 3) return "version_mismatch";
    if (status != 0) return "init_failed";

    const char *reason = "interface_unavailable";
    r->running = running() ? YES : NO;
    void *u = utils();
    if (!u) goto done;
    r->app_match = app_id(u) == expected ? YES : NO;
    if (r->app_match != YES) {
        reason = "app_mismatch";
        goto done;
    }
    void *who = user();
    if (!who) goto done;
    r->logged_on = logged_on(who) ? YES : NO;
    if (r->logged_on != YES) {
        reason = "not_logged_on";
        goto done;
    }
    void *a = apps();
    if (!a) goto done;
    r->subscribed = subscribed(a, expected) ? YES : NO;
    reason = r->running != YES ? "not_running" : r->subscribed == YES ? "verified" : "not_subscribed";
done:
    shutdown();
    return reason;
}

static const char *probe(Report *report) {
    if (!no_arguments()) return "invalid_arguments";
    uint32_t expected = expected_app();
    if (!expected) return "invalid_appid";
    if (!SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)) return "unsafe_search";
    HMODULE lib = local_api();
    if (!lib) return "dll_unavailable";
    const char *reason = check(lib, expected, report);
    FreeLibrary(lib);
    return reason;
}

static const char *answer(Answer value) {
    return value == YES ? "true" : value == NO ? "false" : "unknown";
}

static DWORD emit(HANDLE output, const Report *r, const char *reason) {
    // Only an explicit negative for this app in an online session is denied.
    DWORD code = 2;
    if (r->running == YES && r->initialized == YES &&
        r->app_match == YES && r->logged_on == YES) {
        if (r->subscribed == YES) code = 0;
        if (r->subscribed == NO) code = 1;
    }
    const char *parts[] = {
        "STEAMCHECK_V1 result=", code == 0 ? "ok" : code == 1 ? "denied" : "unknown",
        " reason=", reason,
        " running=", answer(r->running),
        " initialized=", answer(r->initialized),
        " app_match=", answer(r->app_match),
        " logged_on=", answer(r->logged_on),
        " subscribed=", answer(r->subscribed), "\n"
    };
    char line[256];
    DWORD len = 0, written = 0;
    for (size_t i = 0; i < ARRAYSIZE(parts); ++i) {
        for (const char *p = parts[i]; *p; ++p) {
            if (len >= sizeof(line)) return 2;
            line[len++] = *p;
        }
    }
    if (!WriteFile(output, line, len, &written, NULL) || written != len) return 2;
    return code;
}

// No CRT or console window. Keep the report handle private from SDK stdio.
void steamcheck_entry(void) {
    static Report report;
    HANDLE output = GetStdHandle(STD_OUTPUT_HANDLE);
    if (!output || output == INVALID_HANDLE_VALUE) ExitProcess(2);
    SetErrorMode(SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX | SEM_NOOPENFILEERRORBOX);
    const char *reason = "stdio_unavailable";
    if (SetStdHandle(STD_OUTPUT_HANDLE, NULL) && SetStdHandle(STD_ERROR_HANDLE, NULL))
        reason = probe(&report);
    ExitProcess(emit(output, &report, reason));
}
