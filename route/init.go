/*
 * @Author: LinkLeong link@icewhale.org
 * @Date: 2022-11-15 15:51:44
 * @LastEditors: LinkLeong
 * @LastEditTime: 2022-11-15 15:55:16
 * @FilePath: /CasaOS/route/init.go
 * @Description:
 * @Website: https://www.casaos.io
 * Copyright (c) 2022 by icewhale, All Rights Reserved.
 */
package route

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	file1 "github.com/IceWhaleTech/CasaOS-Common/utils/file"
	"github.com/IceWhaleTech/CasaOS-Common/utils/logger"
	"github.com/IceWhaleTech/CasaOS/common"
	"github.com/IceWhaleTech/CasaOS/model"
	"github.com/IceWhaleTech/CasaOS/pkg/config"
	"github.com/IceWhaleTech/CasaOS/pkg/samba"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/encryption"
	"github.com/IceWhaleTech/CasaOS/pkg/utils/file"
	v1 "github.com/IceWhaleTech/CasaOS/route/v1"
	"github.com/IceWhaleTech/CasaOS/service"
	"go.uber.org/zap"
	"golang.org/x/sys/unix"
)

func InitFunction() {
	go InitNetworkMount()
	go InitInfo()
	//go InitZerotier()
}

func InitInfo() {
	mb := model.BaseInfo{}
	if file.Exists(config.AppInfo.DBPath + "/baseinfo.conf") {
		err := json.Unmarshal(file.ReadFullFile(config.AppInfo.DBPath+"/baseinfo.conf"), &mb)
		if err != nil {
			logger.Error("baseinfo.conf", zap.String("error", err.Error()))
		}
	}
	if file.Exists("/etc/CHANNEL") {
		channel := file.ReadFullFile("/etc/CHANNEL")
		mb.Channel = string(channel)
	}
	mac, err := service.MyService.System().GetMacAddress()
	if err != nil {
		logger.Error("GetMacAddress", zap.String("error", err.Error()))
	}
	mb.Hash = encryption.GetMD5ByStr(mac)
	mb.Version = common.VERSION
	osRelease, _ := file1.ReadOSRelease()

	mb.DriveModel = osRelease["MODEL"]
	if len(mb.DriveModel) == 0 {
		mb.DriveModel = "Casa"
	}
	os.Remove(config.AppInfo.DBPath + "/baseinfo.conf")
	by, err := json.Marshal(mb)
	if err != nil {
		logger.Error("init info err", zap.Any("err", err))
		return
	}
	file.WriteToFullPath(by, config.AppInfo.DBPath+"/baseinfo.conf", 0o666)
}

func InitNetworkMount() {
	time.Sleep(time.Second * 10)
	connections := service.MyService.Connections().GetConnectionsList()
	for _, v := range connections {
		remountSambaConnection(fmt.Sprint(v.ID))
	}
	err := service.MyService.Storage().CheckAndMountAll()
	if err != nil {
		logger.Error("mount storage err", zap.Any("err", err))
	}
}

// remountSambaConnection mounts again the shares of a saved connection.
// An unreachable host is not an error of the connection itself, so it is always kept.
func remountSambaConnection(id string) {
	connection := service.MyService.Connections().GetConnectionByID(id)
	directories, err := samba.GetSambaSharesList(connection.Host, connection.Port, connection.Username, connection.Password)
	if err != nil {
		logger.Error("mount samba err", zap.Any("err", err), zap.String("host", connection.Host))
		return
	}
	baseHostPath := "/mnt/" + connection.Host

	mountPointList, err := service.MyService.System().GetDirPath(baseHostPath)
	if err != nil {
		logger.Error("get mount point err", zap.Any("err", err))
		return
	}
	releaseMountPoints(mountPointList)

	for _, v := range directories {
		mountPoint := baseHostPath + "/" + v
		if service.IsMounted(mountPoint) {
			continue // could not be unmounted, do not stack another mount on top
		}
		file.IsNotExistMkDir(mountPoint)
		service.MyService.Connections().MountSmaba(connection.Username, connection.Host, v, connection.Port, mountPoint, connection.Password)
	}
	connection.Directories = strings.Join(directories, ",")
	service.MyService.Connections().UpdateConnection(&connection)
}

// releaseMountPoints unmounts the given paths and removes the directories left empty.
// It must never delete recursively: if a share is still mounted, that would erase remote files.
func releaseMountPoints(mountPoints []model.Path) {
	for _, v := range mountPoints {
		if err := service.MyService.Connections().UnmountSmaba(v.Path); err != nil {
			logger.Error("unmount samba err", zap.Error(err), zap.String("path", v.Path))
			continue
		}
		// rmdir only succeeds on empty directories
		if err := unix.Rmdir(v.Path); err != nil {
			logger.Info("mount point kept", zap.Error(err), zap.String("path", v.Path))
		}
	}
}

func InitZerotier() {
	v1.CheckNetwork()
}
