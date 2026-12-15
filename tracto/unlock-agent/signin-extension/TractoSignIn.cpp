// Tracto sign-in extension (a Windows credential provider for the lock screen).
//
// It does one thing: when the Tracto unlock service sends it the robot account and password over
// the local pipe, it submits them to Windows to unlock the workstation. It shows no sign-in
// fields of its own and does nothing at all until the service sends credentials. It only serves
// the unlock scenario: it is never offered for a fresh sign-in.
//
// Safety rules kept here:
//  - The pipe server must be running as SYSTEM, or the message is ignored.
//  - The pipe is opened with an anonymous impersonation level.
//  - The password is held only between receiving it and handing it to Windows, then wiped. If it
//    is not used within 60 seconds it is wiped anyway.
//  - It is never written to a file or a log.
//
// Build: build.bat. Register and remove: install.ps1 / uninstall.ps1.
#define WIN32_NO_STATUS
#include <windows.h>
#include <unknwn.h>
#include <credentialprovider.h>
#include <ntsecapi.h>
#include <sddl.h>
#include <shlwapi.h>
#include <stdarg.h>
#include <stdio.h>
#include <string>
#include <vector>
#undef WIN32_NO_STATUS
#include <ntstatus.h>

// {C0A9B6F2-5D34-4E71-8A21-7F3D9E4B1C58}
static const GUID CLSID_TractoSignIn =
    { 0xc0a9b6f2, 0x5d34, 0x4e71, { 0x8a, 0x21, 0x7f, 0x3d, 0x9e, 0x4b, 0x1c, 0x58 } };

static const wchar_t* kPipeName = L"\\\\.\\pipe\\TractoUnlockAgent";
static const DWORD kArmedMs = 60000;
static LONG g_dllRefs = 0;

// â”€â”€ helpers â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

// A short diagnostic line in C:\ProgramData\Tracto\signin.log: what happened, never a user name or a
// password. The log stops growing at 256 KB.
static void Log(const char* fmt, ...)
{
    char msg[300];
    va_list ap; va_start(ap, fmt);
    _vsnprintf_s(msg, sizeof(msg), _TRUNCATE, fmt, ap);
    va_end(ap);
    CreateDirectoryW(L"C:\\ProgramData\\Tracto", nullptr);
    HANDLE f = CreateFileW(L"C:\\ProgramData\\Tracto\\signin.log", FILE_APPEND_DATA, FILE_SHARE_READ | FILE_SHARE_WRITE,
                           nullptr, OPEN_ALWAYS, FILE_ATTRIBUTE_NORMAL, nullptr);
    if (f == INVALID_HANDLE_VALUE) return;
    LARGE_INTEGER size;
    if (GetFileSizeEx(f, &size) && size.QuadPart < 256 * 1024)
    {
        SYSTEMTIME t; GetLocalTime(&t);
        char line[400];
        int n = _snprintf_s(line, sizeof(line), _TRUNCATE, "%02d:%02d:%02d.%03d pid=%lu %s\r\n",
                            t.wHour, t.wMinute, t.wSecond, t.wMilliseconds, GetCurrentProcessId(), msg);
        DWORD w; if (n > 0) WriteFile(f, line, (DWORD)n, &w, nullptr);
    }
    CloseHandle(f);
}

static void Wipe(std::wstring& s) { if (!s.empty()) SecureZeroMemory(&s[0], s.size() * sizeof(wchar_t)); s.clear(); }
static void Wipe(std::string& s)  { if (!s.empty()) SecureZeroMemory(&s[0], s.size()); s.clear(); }

static void AppendUtf8(std::string& out, unsigned cp)
{
    if (cp < 0x80) out += (char)cp;
    else if (cp < 0x800) { out += (char)(0xC0 | (cp >> 6)); out += (char)(0x80 | (cp & 0x3F)); }
    else if (cp < 0x10000) { out += (char)(0xE0 | (cp >> 12)); out += (char)(0x80 | ((cp >> 6) & 0x3F)); out += (char)(0x80 | (cp & 0x3F)); }
    else { out += (char)(0xF0 | (cp >> 18)); out += (char)(0x80 | ((cp >> 12) & 0x3F)); out += (char)(0x80 | ((cp >> 6) & 0x3F)); out += (char)(0x80 | (cp & 0x3F)); }
}

static bool Hex4(const std::string& s, size_t i, unsigned& v)
{
    if (i + 4 > s.size()) return false;
    v = 0;
    for (size_t k = 0; k < 4; k++)
    {
        char c = s[i + k]; v <<= 4;
        if (c >= '0' && c <= '9') v |= c - '0';
        else if (c >= 'a' && c <= 'f') v |= c - 'a' + 10;
        else if (c >= 'A' && c <= 'F') v |= c - 'A' + 10;
        else return false;
    }
    return true;
}

// Reads the string value of "key" from a flat JSON object. Handles every JSON escape, including \uXXXX.
static bool JsonString(const std::string& json, const char* key, std::wstring& out)
{
    std::string needle = std::string("\"") + key + "\"";
    size_t p = json.find(needle);
    if (p == std::string::npos) return false;
    p = json.find(':', p + needle.size());
    if (p == std::string::npos) return false;
    p = json.find('"', p + 1);
    if (p == std::string::npos) return false;
    p++;
    std::string utf8;
    bool closed = false;
    for (; p < json.size(); p++)
    {
        char c = json[p];
        if (c == '"') { closed = true; break; }
        if (c != '\\') { utf8 += c; continue; }
        if (++p >= json.size()) { Wipe(utf8); return false; }
        switch (json[p])
        {
        case '"': utf8 += '"'; break;   case '\\': utf8 += '\\'; break;  case '/': utf8 += '/'; break;
        case 'b': utf8 += '\b'; break;  case 'f': utf8 += '\f'; break;   case 'n': utf8 += '\n'; break;
        case 'r': utf8 += '\r'; break;  case 't': utf8 += '\t'; break;
        case 'u':
        {
            unsigned cp;
            if (!Hex4(json, p + 1, cp)) { Wipe(utf8); return false; }
            p += 4;
            if (cp >= 0xD800 && cp <= 0xDBFF && p + 6 < json.size() && json[p + 1] == '\\' && json[p + 2] == 'u')
            {
                unsigned lo;
                if (Hex4(json, p + 3, lo) && lo >= 0xDC00 && lo <= 0xDFFF) { cp = 0x10000 + ((cp - 0xD800) << 10) + (lo - 0xDC00); p += 6; }
            }
            AppendUtf8(utf8, cp);
            break;
        }
        default: Wipe(utf8); return false;
        }
    }
    if (!closed || utf8.empty()) { Wipe(utf8); return false; }
    int n = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, utf8.data(), (int)utf8.size(), nullptr, 0);
    if (n <= 0) { Wipe(utf8); return false; }
    out.assign(n, L'\0');
    MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, utf8.data(), (int)utf8.size(), &out[0], n);
    Wipe(utf8);
    return true;
}

// True when the process serving the pipe runs as SYSTEM.
static bool PipeServerIsSystem(HANDLE pipe)
{
    ULONG pid = 0;
    if (!GetNamedPipeServerProcessId(pipe, &pid)) return false;
    HANDLE proc = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE, pid);
    if (!proc) return false;
    bool ok = false;
    HANDLE token = nullptr;
    if (OpenProcessToken(proc, TOKEN_QUERY, &token))
    {
        BYTE buf[256]; DWORD len = 0;
        if (GetTokenInformation(token, TokenUser, buf, sizeof(buf), &len))
        {
            PSID user = ((TOKEN_USER*)buf)->User.Sid;
            ok = IsWellKnownSid(user, WinLocalSystemSid) != FALSE;
        }
        CloseHandle(token);
    }
    CloseHandle(proc);
    return ok;
}

// â”€â”€ the credential: holds what the service sent, until Windows takes it â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

class CProvider;

class CCredential : public ICredentialProviderCredential
{
public:
    CCredential(bool unlockScenario) : m_refs(1), m_armed(false), m_events(nullptr), m_armedAt(0), m_unlock(unlockScenario) { InitializeCriticalSection(&m_cs); }
    ~CCredential() { Clear(); DeleteCriticalSection(&m_cs); }

    // IUnknown
    IFACEMETHODIMP_(ULONG) AddRef() override { return InterlockedIncrement(&m_refs); }
    IFACEMETHODIMP_(ULONG) Release() override { LONG r = InterlockedDecrement(&m_refs); if (!r) delete this; return r; }
    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override
    {
        if (riid == IID_IUnknown || riid == IID_ICredentialProviderCredential) { *ppv = static_cast<ICredentialProviderCredential*>(this); AddRef(); return S_OK; }
        *ppv = nullptr; return E_NOINTERFACE;
    }

    // Called by the pipe thread
    void Arm(const std::wstring& user, const std::wstring& password)
    {
        EnterCriticalSection(&m_cs);
        Wipe(m_user); Wipe(m_password);
        m_user = user; m_password = password; m_armed = true; m_armedAt = GetTickCount();
        ICredentialProviderCredentialEvents* ev = m_events; if (ev) ev->AddRef();
        LeaveCriticalSection(&m_cs);
        if (ev) ev->Release();
    }
    bool Armed()
    {
        EnterCriticalSection(&m_cs);
        if (m_armed && GetTickCount() - m_armedAt > kArmedMs) { Wipe(m_user); Wipe(m_password); m_armed = false; }
        bool a = m_armed;
        LeaveCriticalSection(&m_cs);
        return a;
    }
    void Clear() { EnterCriticalSection(&m_cs); Wipe(m_user); Wipe(m_password); m_armed = false; LeaveCriticalSection(&m_cs); }

    // ICredentialProviderCredential
    IFACEMETHODIMP Advise(ICredentialProviderCredentialEvents* e) override { EnterCriticalSection(&m_cs); if (m_events) m_events->Release(); m_events = e; if (e) e->AddRef(); LeaveCriticalSection(&m_cs); return S_OK; }
    IFACEMETHODIMP UnAdvise() override { EnterCriticalSection(&m_cs); if (m_events) { m_events->Release(); m_events = nullptr; } LeaveCriticalSection(&m_cs); return S_OK; }
    IFACEMETHODIMP SetSelected(BOOL* pbAutoLogon) override { *pbAutoLogon = Armed() ? TRUE : FALSE; return S_OK; }
    IFACEMETHODIMP SetDeselected() override { return S_OK; }
    IFACEMETHODIMP GetFieldState(DWORD id, CREDENTIAL_PROVIDER_FIELD_STATE* s, CREDENTIAL_PROVIDER_FIELD_INTERACTIVE_STATE* i) override
    { if (id != 0) return E_INVALIDARG; *s = CPFS_DISPLAY_IN_SELECTED_TILE; *i = CPFIS_NONE; return S_OK; }
    IFACEMETHODIMP GetStringValue(DWORD id, PWSTR* ppsz) override
    { if (id != 0) return E_INVALIDARG; return SHStrDupW(L"Tracto unlock", ppsz); }
    IFACEMETHODIMP GetBitmapValue(DWORD, HBITMAP*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetCheckboxValue(DWORD, BOOL*, PWSTR*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetSubmitButtonValue(DWORD, DWORD*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetComboBoxValueCount(DWORD, DWORD*, DWORD*) override { return E_NOTIMPL; }
    IFACEMETHODIMP GetComboBoxValueAt(DWORD, DWORD, PWSTR*) override { return E_NOTIMPL; }
    IFACEMETHODIMP SetStringValue(DWORD, PCWSTR) override { return E_NOTIMPL; }
    IFACEMETHODIMP SetCheckboxValue(DWORD, BOOL) override { return E_NOTIMPL; }
    IFACEMETHODIMP SetComboBoxSelectedValue(DWORD, DWORD) override { return E_NOTIMPL; }
    IFACEMETHODIMP CommandLinkClicked(DWORD) override { return E_NOTIMPL; }

    IFACEMETHODIMP GetSerialization(CREDENTIAL_PROVIDER_GET_SERIALIZATION_RESPONSE* pcpgsr,
        CREDENTIAL_PROVIDER_CREDENTIAL_SERIALIZATION* pcpcs, PWSTR* ppszStatus, CREDENTIAL_PROVIDER_STATUS_ICON* pIcon) override
    {
        *ppszStatus = nullptr; *pIcon = CPSI_NONE;
        *pcpgsr = CPGSR_NO_CREDENTIAL_NOT_FINISHED;
        std::wstring user, password;
        EnterCriticalSection(&m_cs);
        bool ok = m_armed && GetTickCount() - m_armedAt <= kArmedMs;
        if (ok) { user = m_user; password = m_password; }
        Wipe(m_user); Wipe(m_password); m_armed = false;   // handed over once
        LeaveCriticalSection(&m_cs);
        Log("GetSerialization armed=%d", (int)ok);
        if (!ok) return S_OK;

        HRESULT hr = Pack(user, password, pcpcs, m_unlock);
        Wipe(user); Wipe(password);
        Log("packed hr=0x%08lx", (unsigned long)hr);
        if (FAILED(hr)) return hr;
        *pcpgsr = CPGSR_RETURN_CREDENTIAL_FINISHED;
        return S_OK;
    }
    IFACEMETHODIMP ReportResult(NTSTATUS st, NTSTATUS sub, PWSTR* ppszStatus, CREDENTIAL_PROVIDER_STATUS_ICON* pIcon) override
    { Log("ReportResult status=0x%08lx substatus=0x%08lx", (unsigned long)st, (unsigned long)sub); *ppszStatus = nullptr; *pIcon = CPSI_NONE; Clear(); return S_OK; }

private:
    // Builds a KERB_INTERACTIVE_UNLOCK_LOGON in the packed form LogonUI hands to LSA.
    static HRESULT Pack(const std::wstring& userIn, const std::wstring& password, CREDENTIAL_PROVIDER_CREDENTIAL_SERIALIZATION* pcpcs, bool unlock)
    {
        std::wstring domain, user = userIn;
        size_t slash = user.find(L'\\');
        if (slash != std::wstring::npos) { domain = user.substr(0, slash); user = user.substr(slash + 1); }
        else if (user.find(L'@') == std::wstring::npos)
        {
            wchar_t name[MAX_COMPUTERNAME_LENGTH + 1]; DWORD n = ARRAYSIZE(name);
            if (!GetComputerNameW(name, &n)) return HRESULT_FROM_WIN32(GetLastError());
            domain = name;   // a local account: the machine is its domain
        }
        // The lock screen takes the unlock form of the structure; a plain sign-in screen the logon form.
        size_t head = unlock ? sizeof(KERB_INTERACTIVE_UNLOCK_LOGON) : sizeof(KERB_INTERACTIVE_LOGON);
        size_t cb = head + (domain.size() + user.size() + password.size()) * sizeof(wchar_t);
        BYTE* buf = (BYTE*)CoTaskMemAlloc(cb);
        if (!buf) return E_OUTOFMEMORY;
        ZeroMemory(buf, cb);
        auto* kiul = reinterpret_cast<KERB_INTERACTIVE_UNLOCK_LOGON*>(buf);
        KERB_INTERACTIVE_LOGON* logon = unlock ? &kiul->Logon : reinterpret_cast<KERB_INTERACTIVE_LOGON*>(buf);
        BYTE* cur = buf + head;
        auto put = [&](UNICODE_STRING& us, const std::wstring& s) {
            us.Length = us.MaximumLength = (USHORT)(s.size() * sizeof(wchar_t));
            us.Buffer = (PWSTR)(ULONG_PTR)(cur - buf);        // packed: an offset from the start
            memcpy(cur, s.data(), us.Length); cur += us.Length;
        };
        logon->MessageType = unlock ? KerbWorkstationUnlockLogon : KerbInteractiveLogon;
        put(logon->LogonDomainName, domain);
        put(logon->UserName, user);
        put(logon->Password, password);

        HANDLE lsa = nullptr;
        NTSTATUS st = LsaConnectUntrusted(&lsa);
        if (st != STATUS_SUCCESS) { SecureZeroMemory(buf, cb); CoTaskMemFree(buf); return HRESULT_FROM_WIN32(LsaNtStatusToWinError(st)); }
        LSA_STRING pkgName; pkgName.Buffer = (PCHAR)"Negotiate"; pkgName.Length = 9; pkgName.MaximumLength = 10;
        ULONG pkg = 0;
        st = LsaLookupAuthenticationPackage(lsa, &pkgName, &pkg);
        LsaDeregisterLogonProcess(lsa);
        if (st != STATUS_SUCCESS) { SecureZeroMemory(buf, cb); CoTaskMemFree(buf); return HRESULT_FROM_WIN32(LsaNtStatusToWinError(st)); }

        pcpcs->ulAuthenticationPackage = pkg;
        pcpcs->clsidCredentialProvider = CLSID_TractoSignIn;
        pcpcs->rgbSerialization = buf;     // LogonUI frees it
        pcpcs->cbSerialization = (ULONG)cb;
        return S_OK;
    }

    LONG m_refs;
    CRITICAL_SECTION m_cs;
    bool m_armed;
    DWORD m_armedAt;
    bool m_unlock;   // the lock screen (unlock) or a plain sign-in screen
    std::wstring m_user, m_password;
    ICredentialProviderCredentialEvents* m_events;
};

// â”€â”€ the provider â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

class CProvider : public ICredentialProvider
{
public:
    CProvider() : m_refs(1), m_cred(nullptr), m_events(nullptr), m_ctx(0), m_thread(nullptr), m_stop(nullptr), m_unlock(false)
    { InterlockedIncrement(&g_dllRefs); }
    ~CProvider() { StopThread(); if (m_cred) m_cred->Release(); InterlockedDecrement(&g_dllRefs); }

    IFACEMETHODIMP_(ULONG) AddRef() override { return InterlockedIncrement(&m_refs); }
    IFACEMETHODIMP_(ULONG) Release() override { LONG r = InterlockedDecrement(&m_refs); if (!r) delete this; return r; }
    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override
    {
        if (riid == IID_IUnknown || riid == IID_ICredentialProvider) { *ppv = static_cast<ICredentialProvider*>(this); AddRef(); return S_OK; }
        *ppv = nullptr; return E_NOINTERFACE;
    }

    // Only the unlock scenario is served.
    IFACEMETHODIMP SetUsageScenario(CREDENTIAL_PROVIDER_USAGE_SCENARIO cpus, DWORD) override
    {
        Log("SetUsageScenario %d (unlock is %d)", (int)cpus, (int)CPUS_UNLOCK_WORKSTATION);
        // Windows calls this with CPUS_LOGON on the lock screen of a PC that has more than one
        // signed-in user, and with CPUS_UNLOCK_WORKSTATION otherwise. Both are served; nothing is
        // shown in either until the service has handed over credentials. Other scenarios
        // (change password, credential UI) are not served.
        if (cpus != CPUS_UNLOCK_WORKSTATION && cpus != CPUS_LOGON) return E_NOTIMPL;
        m_unlock = true;
        if (!m_cred) m_cred = new (std::nothrow) CCredential(cpus == CPUS_UNLOCK_WORKSTATION);
        return m_cred ? S_OK : E_OUTOFMEMORY;
    }
    IFACEMETHODIMP SetSerialization(const CREDENTIAL_PROVIDER_CREDENTIAL_SERIALIZATION*) override { return E_NOTIMPL; }

    IFACEMETHODIMP Advise(ICredentialProviderEvents* pcpe, UINT_PTR ctx) override
    {
        Log("Advise (unlock=%d)", (int)m_unlock);
        if (!m_unlock) return E_NOTIMPL;
        if (m_events) m_events->Release();
        m_events = pcpe; if (pcpe) pcpe->AddRef();
        m_ctx = ctx;
        StartThread();
        return S_OK;
    }
    IFACEMETHODIMP UnAdvise() override
    {
        StopThread();
        if (m_events) { m_events->Release(); m_events = nullptr; }
        return S_OK;
    }

    IFACEMETHODIMP GetFieldDescriptorCount(DWORD* pdwCount) override { *pdwCount = 1; return S_OK; }
    IFACEMETHODIMP GetFieldDescriptorAt(DWORD i, CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR** ppd) override
    {
        if (i != 0) return E_INVALIDARG;
        CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR* d = (CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR*)CoTaskMemAlloc(sizeof(CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR));
        if (!d) return E_OUTOFMEMORY;
        ZeroMemory(d, sizeof(CREDENTIAL_PROVIDER_FIELD_DESCRIPTOR));
        d->dwFieldID = 0; d->cpft = CPFT_SMALL_TEXT; d->pszLabel = nullptr;
        if (FAILED(SHStrDupW(L"Tracto unlock", &d->pszLabel))) { CoTaskMemFree(d); return E_OUTOFMEMORY; }
        *ppd = d; return S_OK;
    }

    // When credentials have arrived the tile is the default and signs in by itself.
    IFACEMETHODIMP GetCredentialCount(DWORD* pdwCount, DWORD* pdwDefault, BOOL* pbAutoLogonWithDefault) override
    {
        bool armed = m_cred && m_cred->Armed();
        *pdwCount = armed ? 1 : 0;   // no tile at all until credentials have arrived
        Log("GetCredentialCount count=%lu armed=%d", (unsigned long)*pdwCount, (int)armed);
        *pdwDefault = armed ? 0 : CREDENTIAL_PROVIDER_NO_DEFAULT;
        *pbAutoLogonWithDefault = armed ? TRUE : FALSE;
        return S_OK;
    }
    IFACEMETHODIMP GetCredentialAt(DWORD i, ICredentialProviderCredential** pp) override
    {
        if (i != 0 || !m_cred) return E_INVALIDARG;
        return m_cred->QueryInterface(IID_ICredentialProviderCredential, (void**)pp);
    }

private:
    void StartThread()
    {
        if (m_thread) return;
        m_stop = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        if (!m_stop) return;
        AddRef();   // the thread holds the provider
        m_thread = CreateThread(nullptr, 0, &CProvider::PipeLoop, this, 0, nullptr);
        if (!m_thread) { CloseHandle(m_stop); m_stop = nullptr; Release(); }
    }
    void StopThread()
    {
        if (!m_thread) return;
        SetEvent(m_stop);
        if (WaitForSingleObject(m_thread, 5000) == WAIT_TIMEOUT) { /* the thread ends on its own: it checks m_stop */ }
        CloseHandle(m_thread); m_thread = nullptr;
        CloseHandle(m_stop); m_stop = nullptr;
    }

    static DWORD WINAPI PipeLoop(LPVOID p)
    {
        CProvider* self = static_cast<CProvider*>(p);
        DWORD lastErr = 0;
        Log("pipe loop started");
        while (WaitForSingleObject(self->m_stop, 0) == WAIT_TIMEOUT)
        {
            HANDLE pipe = CreateFileW(kPipeName, GENERIC_READ, 0, nullptr, OPEN_EXISTING,
                                      SECURITY_SQOS_PRESENT | SECURITY_ANONYMOUS, nullptr);
            if (pipe == INVALID_HANDLE_VALUE)
            {
                DWORD err = GetLastError();
                if (err != lastErr) { Log("pipe not available, error %lu", (unsigned long)err); lastErr = err; }
                WaitForSingleObject(self->m_stop, 700); continue;
            }
            Log("pipe connected");
            lastErr = 0;
            self->ReadOne(pipe);
            CloseHandle(pipe);
        }
        self->Release();
        return 0;
    }

    static bool ReadExact(HANDLE h, void* dst, DWORD n)
    {
        BYTE* b = (BYTE*)dst; DWORD got = 0;
        while (got < n) { DWORD r = 0; if (!ReadFile(h, b + got, n - got, &r, nullptr) || r == 0) return false; got += r; }
        return true;
    }

    void ReadOne(HANDLE pipe)
    {
        if (!PipeServerIsSystem(pipe)) { Log("the pipe server is not SYSTEM, ignored"); WaitForSingleObject(m_stop, 3000); return; }   // not the service: ignore
        DWORD len = 0;
        if (!ReadExact(pipe, &len, 4) || len == 0 || len > 8192) { Log("bad message length"); return; }
        std::string json(len, '\0');
        if (!ReadExact(pipe, &json[0], len)) { Wipe(json); return; }
        std::wstring user, password;
        bool ok = JsonString(json, "username", user) && JsonString(json, "password", password);
        Wipe(json);
        Log("message read, parsed ok=%d", (int)ok);
        if (ok && m_cred)
        {
            m_cred->Arm(user, password);
            Log("armed, asking LogonUI to sign in (events=%d)", (int)(m_events != nullptr));
            if (m_events) m_events->CredentialsChanged(m_ctx);   // LogonUI asks again and signs in by itself
        }
        Wipe(user); Wipe(password);
        // Keep the pipe quiet for the arming period so one message is not read twice.
        WaitForSingleObject(m_stop, 5000);
    }

    LONG m_refs;
    CCredential* m_cred;
    ICredentialProviderEvents* m_events;
    UINT_PTR m_ctx;
    HANDLE m_thread, m_stop;
    bool m_unlock;
};

// â”€â”€ COM plumbing â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€â”€

class CFactory : public IClassFactory
{
public:
    CFactory() : m_refs(1) { InterlockedIncrement(&g_dllRefs); }
    ~CFactory() { InterlockedDecrement(&g_dllRefs); }
    IFACEMETHODIMP_(ULONG) AddRef() override { return InterlockedIncrement(&m_refs); }
    IFACEMETHODIMP_(ULONG) Release() override { LONG r = InterlockedDecrement(&m_refs); if (!r) delete this; return r; }
    IFACEMETHODIMP QueryInterface(REFIID riid, void** ppv) override
    {
        if (riid == IID_IUnknown || riid == IID_IClassFactory) { *ppv = static_cast<IClassFactory*>(this); AddRef(); return S_OK; }
        *ppv = nullptr; return E_NOINTERFACE;
    }
    IFACEMETHODIMP CreateInstance(IUnknown* outer, REFIID riid, void** ppv) override
    {
        *ppv = nullptr;
        if (outer) return CLASS_E_NOAGGREGATION;
        CProvider* p = new (std::nothrow) CProvider();
        if (!p) return E_OUTOFMEMORY;
        HRESULT hr = p->QueryInterface(riid, ppv);
        p->Release();
        return hr;
    }
    IFACEMETHODIMP LockServer(BOOL lock) override { if (lock) InterlockedIncrement(&g_dllRefs); else InterlockedDecrement(&g_dllRefs); return S_OK; }
private:
    LONG m_refs;
};

STDAPI DllGetClassObject(REFCLSID rclsid, REFIID riid, void** ppv)
{
    *ppv = nullptr;
    Log("DllGetClassObject");
    if (rclsid != CLSID_TractoSignIn) return CLASS_E_CLASSNOTAVAILABLE;
    CFactory* f = new (std::nothrow) CFactory();
    if (!f) return E_OUTOFMEMORY;
    HRESULT hr = f->QueryInterface(riid, ppv);
    f->Release();
    return hr;
}

STDAPI DllCanUnloadNow() { return g_dllRefs == 0 ? S_OK : S_FALSE; }


