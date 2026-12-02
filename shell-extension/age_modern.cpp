// Windows 11 packaged context menu. The legacy handler remains in age_shell.cpp.
#define AGE_MODERN_EXTENSION
#include "age_shell.cpp"
#include <shobjidl.h>

static const CLSID CLSID_AgeEncrypt = {0x893af702,0x31bb,0x4938,{0x9d,0x3d,0x53,0xd4,0xec,0x7b,0xfd,0x75}};
static const CLSID CLSID_AgeDecrypt = {0xee698455,0x39af,0x4c06,{0x8d,0x10,0x78,0xdd,0xd4,0xbd,0x3e,0x4b}};

static HRESULT selected_paths(IShellItemArray* selection, std::vector<std::wstring>& paths, bool decrypt) {
    if (!selection) return E_INVALIDARG;
    DWORD count = 0;
    HRESULT hr = selection->GetCount(&count);
    if (FAILED(hr)) return hr;
    if (!count || count > 10000) return E_FAIL;
    for (DWORD i = 0; i < count; ++i) {
        IShellItem* item = nullptr;
        hr = selection->GetItemAt(i, &item);
        if (FAILED(hr)) return hr;
        PWSTR name = nullptr;
        hr = item->GetDisplayName(SIGDN_FILESYSPATH, &name);
        item->Release();
        if (FAILED(hr)) return hr;
        std::wstring path(name);
        CoTaskMemFree(name);
        if (decrypt && (!encrypted_file(path) || (GetFileAttributesW(path.c_str()) & FILE_ATTRIBUTE_DIRECTORY))) return S_FALSE;
        paths.push_back(std::move(path));
    }
    return S_OK;
}

class ModernCommand final : public IExplorerCommand {
    std::atomic<ULONG> refs_{1};
    bool decrypt_;
public:
    explicit ModernCommand(bool decrypt) : decrypt_(decrypt) { ++server_locks; }
    ~ModernCommand() { --server_locks; }
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER;
        *out = nullptr;
        if (iid != IID_IUnknown && iid != IID_IExplorerCommand) return E_NOINTERFACE;
        *out = static_cast<IExplorerCommand*>(this); AddRef(); return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
    ULONG STDMETHODCALLTYPE Release() override { ULONG n = --refs_; if (!n) delete this; return n; }
    HRESULT STDMETHODCALLTYPE GetTitle(IShellItemArray*, LPWSTR* title) override {
        if (!title) return E_POINTER;
        const wchar_t* text = decrypt_ ? L"age で復号" : L"age で暗号化";
        size_t bytes = (wcslen(text) + 1) * sizeof(wchar_t);
        *title = static_cast<LPWSTR>(CoTaskMemAlloc(bytes));
        if (!*title) return E_OUTOFMEMORY;
        memcpy(*title, text, bytes); return S_OK;
    }
    HRESULT STDMETHODCALLTYPE GetIcon(IShellItemArray*, LPWSTR* icon) override {
        if (!icon) return E_POINTER;
        *icon = nullptr;
        try {
            std::vector<wchar_t> module(32768);
            DWORD n = GetModuleFileNameW(module_handle, module.data(), static_cast<DWORD>(module.size()));
            if (!n || n >= module.size()) return E_FAIL;
            std::wstring path(module.data(), n);
            size_t slash = path.find_last_of(L"\\/");
            if (slash == std::wstring::npos) return E_FAIL;
            path.resize(slash + 1);
            path += L"age-gui.exe,0";
            size_t bytes = (path.size() + 1) * sizeof(wchar_t);
            *icon = static_cast<LPWSTR>(CoTaskMemAlloc(bytes));
            if (!*icon) return E_OUTOFMEMORY;
            memcpy(*icon, path.c_str(), bytes);
            return S_OK;
        } catch (...) { return E_OUTOFMEMORY; }
    }
    HRESULT STDMETHODCALLTYPE GetToolTip(IShellItemArray*, LPWSTR* tip) override { if (tip) *tip = nullptr; return E_NOTIMPL; }
    HRESULT STDMETHODCALLTYPE GetCanonicalName(GUID* guid) override { if (!guid) return E_POINTER; *guid = decrypt_ ? CLSID_AgeDecrypt : CLSID_AgeEncrypt; return S_OK; }
    HRESULT STDMETHODCALLTYPE GetState(IShellItemArray* selection, BOOL, EXPCMDSTATE* state) override {
        if (!state) return E_POINTER;
        try {
            std::vector<std::wstring> paths;
            HRESULT hr = selected_paths(selection, paths, decrypt_);
            *state = hr == S_OK ? ECS_ENABLED : ECS_HIDDEN;
            return S_OK;
        } catch (...) { *state = ECS_HIDDEN; return E_OUTOFMEMORY; }
    }
    HRESULT STDMETHODCALLTYPE Invoke(IShellItemArray* selection, IBindCtx*) override {
        try {
            std::vector<std::wstring> paths;
            HRESULT hr = selected_paths(selection, paths, decrypt_);
            if (hr != S_OK) return E_FAIL;
            std::vector<wchar_t> module(32768);
            DWORD n = GetModuleFileNameW(module_handle, module.data(), static_cast<DWORD>(module.size()));
            if (!n || n >= module.size()) return E_FAIL;
            std::wstring executable(module.data(), n);
            size_t slash = executable.find_last_of(L"\\/");
            if (slash == std::wstring::npos) return E_FAIL;
            executable.resize(slash + 1); executable += L"age-gui.exe";
            std::wstring command;
            if (!build_command(executable, paths, decrypt_, command)) {
                MessageBoxW(nullptr, L"選択されたパスが長すぎます。アプリから対象を選択してください。", L"age GUI", MB_OK | MB_ICONWARNING);
                return HRESULT_FROM_WIN32(ERROR_FILENAME_EXCED_RANGE);
            }
            STARTUPINFOW startup{}; startup.cb = sizeof(startup);
            PROCESS_INFORMATION process{};
            std::vector<wchar_t> args(command.begin(), command.end()); args.push_back(0);
            if (!CreateProcessW(executable.c_str(), args.data(), nullptr, nullptr, FALSE, 0, nullptr, nullptr, &startup, &process)) return HRESULT_FROM_WIN32(GetLastError());
            CloseHandle(process.hThread); CloseHandle(process.hProcess); return S_OK;
        } catch (...) { return E_OUTOFMEMORY; }
    }
    HRESULT STDMETHODCALLTYPE GetFlags(EXPCMDFLAGS* flags) override { if (!flags) return E_POINTER; *flags = ECF_DEFAULT; return S_OK; }
    HRESULT STDMETHODCALLTYPE EnumSubCommands(IEnumExplorerCommand** result) override { if (result) *result = nullptr; return E_NOTIMPL; }
};

class ModernFactory final : public IClassFactory {
    std::atomic<ULONG> refs_{1}; bool decrypt_;
public:
    explicit ModernFactory(bool decrypt) : decrypt_(decrypt) { ++server_locks; }
    ~ModernFactory() { --server_locks; }
    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID iid, void** out) override {
        if (!out) return E_POINTER; *out = nullptr;
        if (iid != IID_IUnknown && iid != IID_IClassFactory) return E_NOINTERFACE;
        *out = static_cast<IClassFactory*>(this); AddRef(); return S_OK;
    }
    ULONG STDMETHODCALLTYPE AddRef() override { return ++refs_; }
    ULONG STDMETHODCALLTYPE Release() override { ULONG n = --refs_; if (!n) delete this; return n; }
    HRESULT STDMETHODCALLTYPE CreateInstance(IUnknown* outer, REFIID iid, void** out) override {
        if (!out) return E_POINTER; *out = nullptr; if (outer) return CLASS_E_NOAGGREGATION;
        auto* object = new (std::nothrow) ModernCommand(decrypt_);
        if (!object) return E_OUTOFMEMORY;
        HRESULT hr = object->QueryInterface(iid, out); object->Release(); return hr;
    }
    HRESULT STDMETHODCALLTYPE LockServer(BOOL lock) override { if (lock) ++server_locks; else --server_locks; return S_OK; }
};

AGE_COM_API DllGetClassObject(REFCLSID clsid, REFIID iid, void** out) {
    if (clsid != CLSID_AgeEncrypt && clsid != CLSID_AgeDecrypt) return CLASS_E_CLASSNOTAVAILABLE;
    auto* factory = new (std::nothrow) ModernFactory(clsid == CLSID_AgeDecrypt);
    if (!factory) return E_OUTOFMEMORY;
    HRESULT hr = factory->QueryInterface(iid, out); factory->Release(); return hr;
}
AGE_COM_API DllCanUnloadNow() { return server_locks.load() == 0 ? S_OK : S_FALSE; }
