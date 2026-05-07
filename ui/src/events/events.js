/*
 * @Author: Jerryk jerry@icewhale.org
 * @Date: 2022-07-14 11:17:17
 * @LastEditors: Jerryk jerry@icewhale.org
 * @LastEditTime: 2023-03-14 14:28:53
 * @FilePath: \CasaOS-UI-0.4.2\src\events\events.js
 * @Description: 
 * 
 * Copyright (c) 2022 by IceWhale, All Rights Reserved. 
 */
// Local EventBus events (Vue.$EventBus.$emit / $on)
const events = {
	SHOW_CHANGE_WALLPAPER_MODAL: 'showChangeWallpaperModal',
	OPEN_APP_STORE_AND_GOTO_SYNCTHING: 'openAppStoreAndGotoSyncing',
	RELOAD_FILE_LIST: 'reloadFileList',
	SHOW_HOME_CONTEXT_MENU: 'showHomeContextMenu',
	RELOAD_APP_LIST: 'reloadAppList',
	UPDATE_SYNC_STATUS: 'updateSyncStatus',
	UN_SHARE: 'unShare',
	GOTO: 'goto',
	SELECT_SHARE: 'selectShare',
	RELOAD_MOUNT_LIST: 'reloadMountList',
	SHOW_MERGER_PANEL: 'showMergerPanel',
	REFRESH_DISKLIST: 'refreshDiskList',
	AFTER_FILES_ENTER: 'afterFilesEnter',
	SHOW_DROP_CONTEXT_MENU: 'showDropContextMenu',
	ACTIVE_DROP_UPLOAD: 'activeDropUpload',
	SHOW_FILES_SIDEBAR: 'showFilesSidebar',
	HIDE_FILES_SIDEBAR: 'hideFilesSidebar',
};
export default events;

// Socket events emitted by the backend via message-bus → socket.io
// Use these constants in all sockets:{} handlers — never hardcode event strings.
export const SOCKET_EVENTS = {
	// main service — periodical.go every 5s
	SYSTEM_UTILIZATION: '6dainas:system:utilization',
	// main service — notify.go / file operations
	FILE_OPERATE:       '6dainas:file:operate',
	// main service — recover.go / rclone mount recovery
	FILE_RECOVER:       '6dainas:file:recover',
	// local-storage service — disk hotplug
	DISK_ADDED:         'local-storage:disk:added',
	DISK_REMOVED:       'local-storage:disk:removed',
	STORAGE_STATUS:     'storage_status',
	// app-management service — app lifecycle
	APP_INSTALL_BEGIN:  'app:install-begin',
	APP_INSTALL_END:    'app:install-end',
	APP_INSTALL_ERROR:  'app:install-error',
	APP_INSTALL_PROGRESS: 'app:install-progress',
	APP_UPDATE_BEGIN:   'app:update-begin',
	APP_UPDATE_END:     'app:update-end',
	APP_APPLY_BEGIN:    'app:apply-changes-begin',
	APP_APPLY_END:      'app:apply-changes-end',
	APP_APPLY_ERROR:    'app:apply-changes-error',
};