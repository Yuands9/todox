package desktop

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
)

const outputSetup = `$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)
`

const selectionScript = outputSetup + `
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$element = [System.Windows.Automation.AutomationElement]::FocusedElement
if ($null -eq $element -or $element.Current.IsPassword) { return }
$selectionPattern = $null
if ($element.TryGetCurrentPattern([System.Windows.Automation.TextPattern]::Pattern, [ref]$selectionPattern)) {
    $parts = @($selectionPattern.GetSelection() | ForEach-Object { $_.GetText(8000) })
    [Console]::Write(($parts -join [Environment]::NewLine))
}
`

const ocrScript = outputSetup + `
Add-Type -AssemblyName System.Runtime.WindowsRuntime
$null = [Windows.Storage.StorageFile, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Storage.FileAccessMode, Windows.Storage, ContentType=WindowsRuntime]
$null = [Windows.Storage.Streams.IRandomAccessStream, Windows.Storage.Streams, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapDecoder, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.SoftwareBitmap, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapPixelFormat, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Graphics.Imaging.BitmapAlphaMode, Windows.Graphics.Imaging, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrEngine, Windows.Media.Ocr, ContentType=WindowsRuntime]
$null = [Windows.Media.Ocr.OcrResult, Windows.Media.Ocr, ContentType=WindowsRuntime]
$toTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
    $_.Name -eq 'AsTask' -and $_.IsGenericMethodDefinition -and
    $_.GetGenericArguments().Length -eq 1 -and $_.GetParameters().Length -eq 1 -and
    $_.GetParameters()[0].ParameterType.Name -eq ('IAsyncOperation' + [char]96 + '1')
} | Select-Object -First 1
function Await-Result($operation, [Type]$resultType) {
    $task = $toTask.MakeGenericMethod($resultType).Invoke($null, @($operation))
    $task.GetAwaiter().GetResult()
}
$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromUserProfileLanguages()
if ($null -eq $engine) { exit 2 }
$file = Await-Result ([Windows.Storage.StorageFile]::GetFileFromPathAsync($env:TODOX_OCR_FILE)) ([Windows.Storage.StorageFile])
$stream = Await-Result ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
try {
    $decoder = Await-Result ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
    $maxDimension = [Windows.Media.Ocr.OcrEngine]::MaxImageDimension
    if ($decoder.PixelWidth -gt $maxDimension -or $decoder.PixelHeight -gt $maxDimension) { exit 3 }
    $bitmap = Await-Result ($decoder.GetSoftwareBitmapAsync([Windows.Graphics.Imaging.BitmapPixelFormat]::Bgra8, [Windows.Graphics.Imaging.BitmapAlphaMode]::Premultiplied)) ([Windows.Graphics.Imaging.SoftwareBitmap])
    try {
        $result = Await-Result ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
        [Console]::Write($result.Text)
    } finally { $bitmap.Dispose() }
} finally { $stream.Dispose() }
`

func SelectedText(ctx context.Context) (text, source string, err error) {
	text, err = desktopService(ctx, 3500*time.Millisecond, selectionScript, "")
	return text, "", err
}

func OCR(ctx context.Context, picture []byte) (string, error) {
	file, err := os.CreateTemp("", "todox-ocr-*.img")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(picture)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", err
	}
	text, err := desktopService(ctx, 12*time.Second, ocrScript, file.Name())
	if err != nil || text == "" {
		return "", errors.New("Windows OCR 无法识别该截图，请检查语言组件或手动输入")
	}
	return text, nil
}

func desktopService(ctx context.Context, timeout time.Duration, script, screenshot string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	encoded := utf16.Encode([]rune(script))
	command := make([]byte, 2*len(encoded))
	for i, value := range encoded {
		binary.LittleEndian.PutUint16(command[i*2:], value)
	}
	process := exec.CommandContext(ctx, shell, "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", base64.StdEncoding.EncodeToString(command))
	process.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if screenshot != "" {
		process.Env = append(os.Environ(), "TODOX_OCR_FILE="+screenshot)
	}
	output, err := process.Output()
	if err != nil {
		return "", errors.New("Windows 服务暂不可用")
	}
	text := strings.TrimSpace(string(output))
	return text, nil
}
