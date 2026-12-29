package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestWineHintSignals(t *testing.T) {
	const (
		mfc    = "00fc:err:module:import_dll Library MFC42.DLL (required by L\"Demo.exe\") not found"
		dll    = "err:module:import_dll Library Sample.dll (required by L\"Private/MFC42.DLL\") not found"
		loader = ":err:module:loader_init Importing dlls for L\"Private/Demo.exe\" failed, status c0000135"
		seh    = "00ac:err:seh:NtRaiseException frame invalid => unable to dispatch exception."
		draw   = "BasicDrawDevice: error: Faild to create Direct3D9 Device."
	)
	for _, tc := range []struct{ line, text string }{
		{mfc, "获授权的微软运行库"},
		{dll, "所需运行库"},
		{"err:module:import_dll Library MFC42.DLL.extra not found", "所需运行库"},
		{loader, "所需运行库"},
		{seh, "未处理异常"},
		{"err:seh:NtRaiseException Unhandled exception code 1", "未处理异常"},
		{draw, "Direct3D 9"},
		{"BasicDrawDevice: Failed to create Direct3D9 Device", "Direct3D 9"},
		{seh + "\r" + loader + "\r\n" + mfc + "\n" + dll, "MFC42"},
	} {
		for _, line := range []string{tc.line, strings.ToUpper(tc.line) + "\r\n"} {
			var h wineHint
			for i := 0; i < len(line); i++ {
				n, err := h.Write([]byte{line[i]})
				if n != 1 || err != nil {
					t.Fatal(n, err)
				}
			}
			got := h.message()
			if !strings.Contains(got, tc.text) || got != h.message() {
				t.Fatalf("want %q, got %q", tc.text, got)
			}
			if strings.Contains(got, "Sample") || strings.Contains(got, "Private") || strings.Contains(got, "Demo") {
				t.Fatal("echoed input")
			}
		}
	}
}

func TestWineHintIgnoresNoise(t *testing.T) {
	for _, line := range []string{
		"", "wine: built without Vulkan support",
		"00a0:fixme:module:import_dll Library MFC42.DLL not found",
		"err:module:import_dll Library MFC42.DLL loaded",
		"err:module:import_dll Library Sample.dll not foundry",
		"err:module:import_dll Library Sample.dll\nnot found",
		"err:module:loader_init Importing dlls\rfailed",
		"err:module:loader_init Importing dlls for L\"Sample failed.exe\"",
		"err:module:loader_init Importing dlls for X failedness",
		"noterr:module:import_dll Library Sample.dll not found",
		"trace:seh:NtRaiseException unable to dispatch exception",
		"err:seh:NtRaiseException handled exception",
		"BasicDrawDevice: built without Vulkan support",
		"BasicDrawDevice: failed to create Direct3D9 DeviceContext",
		"failed to create Direct3D9 Device",
	} {
		var h wineHint
		h.Write([]byte(line))
		if got := h.message(); got != "" {
			t.Errorf("%q produced %q", line, got)
		}
	}
}

func TestWineHintLongLine(t *testing.T) {
	chunk := bytes.Repeat([]byte("X"), 4096)
	var h wineHint
	for range 64 {
		h.Write(chunk)
	}
	h.Write([]byte("\nerr:module:import_dll Library MFC42.dll (required by L\""))
	for range 64 {
		if n, err := h.Write(chunk); n != len(chunk) || err != nil {
			t.Fatal(n, err)
		}
	}
	h.Write([]byte("\") not found"))
	if !strings.Contains(h.message(), "MFC42") {
		t.Fatal(h.message())
	}
}

func TestWineHintNoBuffering(t *testing.T) {
	chunk := []byte("err:module:loader_init Importing dlls for L\"Demo.exe\" failed, status c0000135")
	if n := testing.AllocsPerRun(100, func() {
		var h wineHint
		h.Write(chunk[:8])
		h.Write(chunk[8:])
		_ = h.message()
	}); n != 0 {
		t.Fatalf("unexpected allocations per stream: %v", n)
	}
}
