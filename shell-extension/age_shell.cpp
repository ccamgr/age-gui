// Windows Explorer bridge. Cryptographic work remains in the Go application.
#ifndef UNICODE
#define UNICODE
#endif
#ifndef _UNICODE
#define _UNICODE
#endif
#include <windows.h>
#include <shellapi.h>
#include <shlobj.h>
#include <objbase.h>
#include <atomic>
#include <new>
#include <string>
#include <vector>

#ifdef _MSC_VER
#pragma comment(linker, "/EXPORT:DllGetClassObject")
#pragma comment(linker, "/EXPORT:DllCanUnloadNow")
#define AGE_COM_API STDAPI
#else
#define AGE_COM_API extern "C" __declspec(dllexport) HRESULT WINAPI
#endif

// {D763090D-1679-48E0-ABF7-8762E48EC83D}
static const CLSID CLSID_AgeGui = {0xd763090d, 0x1679, 0x48e0, {0xab, 0xf7, 0x87, 0x62, 0xe4, 0x8e, 0xc8, 0x3d}};
static HMODULE module_handle;
static std::atomic<long> server_locks{0};
struct Medium {
    STGMEDIUM value{};
    ~Medium() { if (value.tymed) ReleaseStgMedium(&value); }
};

static std::wstring quote(const std::wstring& value) {
    std::wstring result = L"\"";
    size_t slashes = 0;
    for (wchar_t c : value) {
        if (c == L'\\') { ++slashes; continue; }
        if (c == L'\"') result.append(slashes * 2 + 1, L'\\');
        else result.append(slashes, L'\\');
        slashes = 0;
        result.push_back(c);
    }
    result.append(slashes * 2, L'\\');
    result.push_back(L'\"');
    return result;
}

static bool encrypted_file(const std::wstring& name) {
    if (name.size() < 4) return false;
    return _wcsicmp(name.c_str() + name.size() - 4, L".age") == 0;
}

static bool build_command(const std::wstring& executable, const std::vector<std::wstring>& paths, bool decrypt, std::wstring& command) {
    command = quote(executable) + (decrypt ? L" --decrypt" : L" --encrypt");
    for (const auto& path : paths) {
        command += L" "; command += quote(path);
        if (command.size() >= 32767) return false;
    }
    return true;
}

class Extension final : public IShellExtInit, public IContextMenu {
    std::atomic<ULONG> refs_{1};
    std::vector<std::wstring> paths_;
    bool decrypt_available_ = false;
public:
    Extension() { ++server_locks; }
    ~Extension() { --server_locks; }
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (iid == IID_IUnknown || iid == IID_IShellExtInit) *out = static_cast<IShellExtInit*>(this);
        else if (iid == IID_IContextMenu) *out = static_cast<IContextMenu*>(this);
        else return E_NOINTERFACE;
        AddRef(); return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
    ULONG STDMETHODCALLTYPE Release() override { ULONG n = --refs_; if (!n) delete this; return n; }
    HRESULT STDMETHODCALLTYPE Initialize(PCIDLIST_ABSOLUTE, IDataObject* data, HKEY) override {
        try { return initialize(data); } catch (...) { paths_.clear(); return E_OUTOFMEMORY; }
    }
    HRESULT initialize(IDataObject* data) {
        paths_.clear(); decrypt_available_ = false;
        if (!data) return E_INVALIDARG;
        FORMATETC format = {CF_HDROP, nullptr, DVASPECT_CONTENT, -1, TYMED_HGLOBAL};
        Medium medium;
        HRESULT hr = data->GetData(&format, &medium.value);
        if (FAILED(hr)) return hr;
        HDROP drop = static_cast<HDROP>(medium.value.hGlobal);
        UINT count = DragQueryFileW(drop, 0xffffffff, nullptr, 0);
        if (count == 0 || count > 10000) return E_FAIL;
        bool all_encrypted = true;
        for (UINT i = 0; i < count; ++i) {
            UINT n = DragQueryFileW(drop, i, nullptr, 0);
            if (!n || n > 32767) { paths_.clear(); break; }
            std::vector<wchar_t> buffer(static_cast<size_t>(n) + 1);
            if (DragQueryFileW(drop, i, buffer.data(), n + 1) != n) { paths_.clear(); break; }
            paths_.emplace_back(buffer.data(), n);
            all_encrypted = all_encrypted && encrypted_file(paths_.back());
        }
        if (paths_.empty()) return E_FAIL;
        decrypt_available_ = all_encrypted;
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE QueryContextMenu(HMENU menu, UINT index, UINT first, UINT last, UINT flags) override {
        if ((flags & CMF_DEFAULTONLY) || paths_.empty() || first > last) return MAKE_HRESULT(SEVERITY_SUCCESS, 0, 0);
        if (!InsertMenuW(menu, index, MF_BYPOSITION | MF_STRING, first, L"age で暗号化")) return HRESULT_FROM_WIN32(GetLastError());
        UINT used = 1;
        if (decrypt_available_ && first < last) {
            if (!InsertMenuW(menu, index + 1, MF_BYPOSITION | MF_STRING, first + 1, L"age で復号")) return HRESULT_FROM_WIN32(GetLastError());
            used = 2;
        }
        return MAKE_HRESULT(SEVERITY_SUCCESS, 0, used);
    }
    HRESULT STDMETHODCALLTYPE InvokeCommand(CMINVOKECOMMANDINFO* info) override {
        try { return invoke(info); } catch (...) { return E_OUTOFMEMORY; }
    }
    HRESULT invoke(CMINVOKECOMMANDINFO* info) {
        if (!info || HIWORD(info->lpVerb) != 0) return E_INVALIDARG;
        const UINT verb = LOWORD(info->lpVerb);
        if (verb > 1 || (verb == 1 && !decrypt_available_) || paths_.empty()) return E_INVALIDARG;
        std::vector<wchar_t> module(32768);
        DWORD length = GetModuleFileNameW(module_handle, module.data(), static_cast<DWORD>(module.size()));
        if (!length || length >= module.size()) return E_FAIL;
        std::wstring executable(module.data(), length);
        size_t slash = executable.find_last_of(L"\\/");
        if (slash == std::wstring::npos) return E_FAIL;
        executable.resize(slash + 1);
        executable += L"age-gui.exe";
        std::wstring command;
        if (!build_command(executable, paths_, verb == 1, command)) {
            MessageBoxW(info->hwnd, L"選択されたパスが長すぎます。アプリから対象を選択してください。", L"age GUI", MB_OK | MB_ICONWARNING);
            return HRESULT_FROM_WIN32(ERROR_FILENAME_EXCED_RANGE);
        }
        STARTUPINFOW startup{}; startup.cb = sizeof(startup);
        PROCESS_INFORMATION process{};
        std::vector<wchar_t> mutable_command(command.begin(), command.end()); mutable_command.push_back(0);
        if (!CreateProcessW(executable.c_str(), mutable_command.data(), nullptr, nullptr, FALSE, 0, nullptr, nullptr, &startup, &process)) return HRESULT_FROM_WIN32(GetLastError());
        CloseHandle(process.hThread); CloseHandle(process.hProcess);
        return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetCommandString(UINT_PTR, UINT, UINT*, LPSTR, UINT) override { return E_NOTIMPL; }
};

class Factory final : public IClassFactory {
    std::atomic<ULONG> refs_{1};
public:
    Factory() { ++server_locks; }
    ~Factory() { --server_locks; }
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (iid != IID_IUnknown && iid != IID_IClassFactory) return E_NOINTERFACE;
        *out = static_cast<IClassFactory*>(this); AddRef(); return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
    ULONG STDMETHODCALLTYPE Release() override { ULONG n = --refs_; if (!n) delete this; return n; }
    HRESULT STDMETHODCALLTYPE CreateInstance(IUnknown* outer, REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (outer) return CLASS_E_NOAGGREGATION;
        auto* object = new (std::nothrow) Extension();
        if (!object) return E_OUTOFMEMORY;
        HRESULT hr = object->QueryInterface(iid, out); object->Release(); return hr;
    }
    HRESULT STDMETHODCALLTYPE LockServer(BOOL lock) override { if (lock) ++server_locks; else --server_locks; return S_OK; }
};

extern "C" BOOL WINAPI DllMain(HINSTANCE instance, DWORD reason, LPVOID) {
    if (reason == DLL_PROCESS_ATTACH) { module_handle = instance; DisableThreadLibraryCalls(instance); }
    return TRUE;
}
#ifndef AGE_MODERN_EXTENSION
AGE_COM_API DllGetClassObject(REFCLSID clsid, REFIID iid, void** out) {
    if (clsid != CLSID_AgeGui) return CLASS_E_CLASSNOTAVAILABLE;
    auto* factory = new (std::nothrow) Factory();
    if (!factory) return E_OUTOFMEMORY;
    HRESULT hr = factory->QueryInterface(iid, out); factory->Release(); return hr;
}
AGE_COM_API DllCanUnloadNow() { return server_locks.load() == 0 ? S_OK : S_FALSE; }
#endif
