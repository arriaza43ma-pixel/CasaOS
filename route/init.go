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

const sambaRetryInterval = time.Minute

// listSambaShares is a variable so that tests do not need a samba server.
var listSambaShares = samba.GetSambaSharesList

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
	ids := []string{}
	for _, v := range connections {
		ids = append(ids, fmt.Sprint(v.ID))
	}
	offline := remountSambaConnections(ids, true)

	err := service.MyService.Storage().CheckAndMountAll()
	if err != nil {
		logger.Error("mount storage err", zap.Any("err", err))
	}

	retrySambaConnections(offline, sambaRetryInterval)
}

// retrySambaConnections keeps trying until every host has answered or its connection is deleted.
func retrySambaConnections(ids []string, interval time.Duration) {
	for len(ids) > 0 {
		time.Sleep(interval)
		ids = remountSambaConnections(ids, false)
	}
}

// remountSambaConnections returns the connections whose host is offline.
func remountSambaConnections(ids []string, logOffline bool) []string {
	offline := []string{}
	for _, id := range ids {
		err := remountSambaConnection(id)
		if samba.IsUnreachable(err) {
			offline = append(offline, id)
			if !logOffline {
				continue
			}
		}
		if err != nil {
			logger.Error("mount samba err", zap.Error(err), zap.String("id", id))
		}
	}
	return offline
}

// remountSambaConnection mounts again the shares of a saved connection.
// An unreachable host is not an error of the connection itself, so it is always kept.
func remountSambaConnection(id string) error {
	connection := service.MyService.Connections().GetConnectionByID(id)
	if connection.Username == "" {
		return nil // deleted
	}
	directories, err := listSambaShares(connection.Host, connection.Port, connection.Username, connection.Password)
	if err != nil {
		return err
	}

	service.SambaMountLock.Lock()
	defer service.SambaMountLock.Unlock()
	if service.MyService.Connections().GetConnectionByID(id).Username == "" {
		return nil // deleted while waiting for the host, saving it would bring it back
	}

	baseHostPath := "/mnt/" + connection.Host
	file.IsNotExistMkDir(baseHostPath)
	mountPointList, err := service.MyService.System().GetDirPath(baseHostPath)
	if err != nil {
		return err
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
	logger.Info("samba connection mounted", zap.String("host", connection.Host))
	return nil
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
