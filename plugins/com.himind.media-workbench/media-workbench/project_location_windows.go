package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

func userDocumentsDirectory() (string, error) {
	const csidlPersonal = 5
	getFolderPath := syscall.NewLazyDLL("shell32.dll").NewProc("SHGetFolderPathW")
	var path [syscall.MAX_PATH]uint16
	status, _, _ := getFolderPath.Call(0, csidlPersonal, 0, 0, uintptr(unsafe.Pointer(&path[0])))
	if status != 0 || path[0] == 0 {
		return "", fmt.Errorf("无法读取 Windows 文档文件夹（0x%08x）", uint32(status))
	}
	return syscall.UTF16ToString(path[:]), nil
}
