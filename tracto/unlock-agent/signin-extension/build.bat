@echo off
rem Builds TractoSignIn.dll (64-bit). Needs the C++ build tools and the Windows SDK.
setlocal
set "VCVARS="
for %%P in ("%ProgramFiles(x86)%\Microsoft Visual Studio\2022\BuildTools" "%ProgramFiles%\Microsoft Visual Studio\2022\BuildTools" "%ProgramFiles%\Microsoft Visual Studio\2022\Community" "%ProgramFiles%\Microsoft Visual Studio\2022\Professional" "%ProgramFiles%\Microsoft Visual Studio\2022\Enterprise" "H:\Program Files (x86)\Microsoft Visual Studio\2022\BuildTools") do (
  if exist "%%~P\VC\Auxiliary\Build\vcvars64.bat" set "VCVARS=%%~P\VC\Auxiliary\Build\vcvars64.bat"
)
if "%VCVARS%"=="" ( echo C++ build tools not found. & exit /b 1 )
call "%VCVARS%" >nul
cd /d "%~dp0"
if not exist out mkdir out
cl /nologo /LD /EHsc /O2 /W4 /GS /guard:cf /DUNICODE /D_UNICODE /Fo:out\ /Fe:out\TractoSignIn.dll TractoSignIn.cpp /link /DEF:TractoSignIn.def /DYNAMICBASE /NXCOMPAT /guard:cf ole32.lib advapi32.lib secur32.lib shlwapi.lib shell32.lib
exit /b %errorlevel%
