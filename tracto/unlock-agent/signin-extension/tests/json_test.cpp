// Checks the JSON reading of the sign-in extension against what the unlock service really sends
// (System.Text.Json escapes quotes, backslashes, angle brackets, accents and emoji as \uXXXX).
#include "../TractoSignIn.cpp"
#include <cstdio>

static int failures = 0;
static void Check(bool ok, const char* what) { printf("%s: %s\n", ok ? "ok  " : "FAIL", what); if (!ok) failures++; }

int main()
{
    // password: Pa"ss\wo/rd#<é😀>+'&   user: MACHINE\robot
    std::string json =
        "{\"requestId\":\"r1\",\"username\":\"MACHINE\\\\robot\","
        "\"password\":\"Pa\\u0022ss\\\\wo/rd#\\u003C\\u00E9\\uD83D\\uDE00\\u003E\\u002B\\u0027\\u0026\"}";
    std::wstring user, pw;
    Check(JsonString(json, "username", user), "username found");
    Check(user == L"MACHINE\\robot", "username text");
    Check(JsonString(json, "password", pw), "password found");
    Check(pw == L"Pa\"ss\\wo/rd#<\u00E9\U0001F600>+'&" || pw == std::wstring(L"Pa\"ss\\wo/rd#<\u00E9") + L"\xD83D\xDE00" + L">+'&", "password text with escapes, accent and emoji");

    std::wstring none;
    Check(!JsonString(json, "missing", none), "missing key is refused");
    Check(!JsonString("{\"password\":\"abc", "password", none), "unterminated string is refused");
    Check(!JsonString("{\"password\":\"bad\\q\"}", "password", none), "unknown escape is refused");
    Check(!JsonString("{\"password\":\"\"}", "password", none), "empty password is refused");
    printf(failures ? "FAILED\n" : "ALL OK\n");
    return failures ? 1 : 0;
}

