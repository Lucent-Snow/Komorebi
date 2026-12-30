// Run a single Windows process against a local Steamworks bridge in a dedicated
// Wine prefix. The client library and the signed-in Mac Steam process make the
// actual access decisions. No account data or entitlement is recorded here.
#define WIN32_LEAN_AND_MEAN
#define _WIN32_WINNT 0x0602
#include <windows.h>
#include <wchar.h>
#include <stdbool.h>
#include <stdint.h>

static const WCHAR active[] = L"Software\\Valve\\Steam\\ActiveProcess";
static WCHAR command[32768], cwd[32768];

static bool in_prefix(void) {
    WCHAR id[11], app[11], prefix[4096];
    DWORD n = GetEnvironmentVariableW(L"SteamAppId", id, ARRAYSIZE(id));
    DWORD m = GetEnvironmentVariableW(L"SteamGameId", app, ARRAYSIZE(app));
    DWORD p = GetEnvironmentVariableW(L"WINEPREFIX", prefix, ARRAYSIZE(prefix));
    static const WCHAR part[] = L"/Wine/steam-";
    if (!n || n >= ARRAYSIZE(id) || n != m || id[0] == L'0' || wcscmp(app, id) ||
        p >= ARRAYSIZE(prefix) || p < ARRAYSIZE(part) + n || prefix[0] != L'/' ||
        wcsncmp(prefix + p - n - (ARRAYSIZE(part) - 1), part, ARRAYSIZE(part) - 1) ||
        wcscmp(prefix + p - n, id) ||
        !GetEnvironmentVariableW(L"STEAM_COMPAT_CLIENT_INSTALL_PATH", NULL, 0) ||
        !GetProcAddress(GetModuleHandleW(L"ntdll.dll"), "wine_get_version")) return false;
    uint32_t v = 0;
    for (DWORD i = 0; i < n; ++i) {
        uint32_t digit = id[i] - L'0';
        if (digit > 9 || v > (INT32_MAX - digit) / 10) return false;
        v = v * 10 + digit;
    }
    return true;
}

static bool file(const WCHAR *path) {
    DWORD a = GetFileAttributesW(path);
    return a != INVALID_FILE_ATTRIBUTES && !(a & (FILE_ATTRIBUTE_DIRECTORY | FILE_ATTRIBUTE_REPARSE_POINT));
}

static bool prepare(const WCHAR *target) {
    size_t n = wcslen(target);
    if (n < 8 || n > ARRAYSIZE(command) - 3 ||
        (target[0] != L'Z' && target[0] != L'C') || target[1] != L':' || target[2] != L'\\' ||
        wcspbrk(target + 2, L"\"/:*?<>|") || _wcsicmp(target + n - 4, L".exe") || !file(target))
        return false;
    command[0] = L'"';
    memcpy(command + 1, target, n * sizeof(WCHAR));
    command[n + 1] = L'"';
    command[n + 2] = 0;
    wcscpy(cwd, target);
    WCHAR *end = wcsrchr(cwd, L'\\');
    if (end == cwd + 2) ++end;
    *end = 0;
    return true;
}

static bool put(HKEY key, const WCHAR *name, const WCHAR *value) {
    return RegSetValueExW(key, name, 0, REG_SZ, (const BYTE *)value,
                           (lstrlenW(value) + 1) * sizeof(WCHAR)) == ERROR_SUCCESS;
}

static bool publish(HKEY key, DWORD pid) {
    WCHAR path[1024];
    DWORD n = GetModuleFileNameW(NULL, path, ARRAYSIZE(path));
    if (!n || n >= ARRAYSIZE(path)) return false;
    WCHAR *leaf = wcsrchr(path, L'\\');
    if (!leaf || (size_t)(++leaf - path) > ARRAYSIZE(path) - 48) return false;
    *leaf = 0;
    if (!put(key, L"SteamPath", path)) return false;
    wcscpy(leaf, L"i386-windows\\lsteamclient.dll");
    if (!file(path) || !put(key, L"SteamClientDll", path)) return false;
    wcscpy(leaf, L"x86_64-windows\\lsteamclient.dll");
    if (!file(path) || !put(key, L"SteamClientDll64", path)) return false;
    return RegSetValueExW(key, L"pid", 0, REG_DWORD, (const BYTE *)&pid, sizeof(pid)) == ERROR_SUCCESS;
}

int wmain(int argc, WCHAR **argv) {
    if (argc != 2 || !in_prefix()) return 120;
    if (!prepare(argv[1]) || !SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_SYSTEM32)) return 121;

    // Exclusive create also covers concurrent attempts from another shelf.
    // Never edit or remove a key owned by an existing Steam/Wine session.
    HKEY key;
    DWORD created;
    if (RegCreateKeyExW(HKEY_CURRENT_USER, active, 0, NULL, REG_OPTION_VOLATILE,
                        KEY_SET_VALUE, NULL, &key, &created) != ERROR_SUCCESS) return 122;
    if (created != REG_CREATED_NEW_KEY) {
        RegCloseKey(key);
        return 123;
    }
    STARTUPINFOW si = {0};
    si.cb = sizeof(si);
    PROCESS_INFORMATION pi = {0};
    DWORD code = 124;
    if (publish(key, GetCurrentProcessId()) &&
        CreateProcessW(argv[1], command, NULL, NULL, TRUE, 0, NULL, cwd, &si, &pi)) {
        CloseHandle(pi.hThread);
        if (WaitForSingleObject(pi.hProcess, INFINITE) == WAIT_OBJECT_0)
            GetExitCodeProcess(pi.hProcess, &code);
        CloseHandle(pi.hProcess);
    }
    RegCloseKey(key);
    RegDeleteKeyW(HKEY_CURRENT_USER, active);
    return (int)code;
}
