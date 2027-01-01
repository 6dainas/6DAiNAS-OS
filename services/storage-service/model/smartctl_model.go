package model

import "encoding/json"

// SmartStatus is smartctl's overall health verdict. Reported is false when
// smartctl gave no verdict at all, as for virtual disks (WSL, cloud volumes)
// that do not support SMART: such a disk is not known to be damaged.
type SmartStatus struct {
	Passed   bool `json:"passed"`
	Reported bool `json:"-"`
}

func (s *SmartStatus) UnmarshalJSON(data []byte) error {
	var raw struct {
		Passed *bool `json:"passed"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	s.Reported = raw.Passed != nil
	s.Passed = raw.Passed != nil && *raw.Passed
	return nil
}

type SmartctlA struct {
	Smartctl struct {
		Version      []int    `json:"version"`
		SvnRevision  string   `json:"svn_revision"`
		PlatformInfo string   `json:"platform_info"`
		BuildInfo    string   `json:"build_info"`
		Argv         []string `json:"argv"`
		ExitStatus   int      `json:"exit_status"`
		Messages     []struct {
			String   string `json:"string"`
			Severity string `json:"severity"`
		} `json:"messages"`
	} `json:"smartctl"`
	Device struct {
		Name     string `json:"name"`
		InfoName string `json:"info_name"`
		Type     string `json:"type"`
		Protocol string `json:"protocol"`
	} `json:"device"`
	ModelName       string `json:"model_name"`
	SerialNumber    string `json:"serial_number"`
	FirmwareVersion string `json:"firmware_version"`
	UserCapacity    struct {
		Blocks int   `json:"blocks"`
		Bytes  int64 `json:"bytes"`
	} `json:"user_capacity"`
	SmartStatus  SmartStatus `json:"smart_status"`
	AtaSmartData struct {
		OfflineDataCollection struct {
			Status struct {
				Value  int    `json:"value"`
				String string `json:"string"`
			} `json:"status"`
			CompletionSeconds int `json:"completion_seconds"`
		} `json:"offline_data_collection"`
		SelfTest struct {
			Status struct {
				Value  int    `json:"value"`
				String string `json:"string"`
				Passed bool   `json:"passed"`
			} `json:"status"`
			PollingMinutes struct {
				Short      int `json:"short"`
				Extended   int `json:"extended"`
				Conveyance int `json:"conveyance"`
			} `json:"polling_minutes"`
		} `json:"self_test"`
		Capabilities struct {
			Values                        []int `json:"values"`
			ExecOfflineImmediateSupported bool  `json:"exec_offline_immediate_supported"`
			OfflineIsAbortedUponNewCmd    bool  `json:"offline_is_aborted_upon_new_cmd"`
			OfflineSurfaceScanSupported   bool  `json:"offline_surface_scan_supported"`
			SelfTestsSupported            bool  `json:"self_tests_supported"`
			ConveyanceSelfTestSupported   bool  `json:"conveyance_self_test_supported"`
			SelectiveSelfTestSupported    bool  `json:"selective_self_test_supported"`
			AttributeAutosaveEnabled      bool  `json:"attribute_autosave_enabled"`
			ErrorLoggingSupported         bool  `json:"error_logging_supported"`
			GpLoggingSupported            bool  `json:"gp_logging_supported"`
		} `json:"capabilities"`
	} `json:"ata_smart_data"`
	PowerOnTime struct {
		Hours int `json:"hours"`
	} `json:"power_on_time"`
	PowerCycleCount int `json:"power_cycle_count"`
	Temperature     struct {
		Current int `json:"current"`
	} `json:"temperature"`
	AtaSmartAttributes struct {
		Table []SmartAttribute `json:"table"`
	} `json:"ata_smart_attributes"`
	NvmeHealth *NvmeHealth `json:"nvme_smart_health_information_log"`
	// ScsiGrownDefects is the SAS counterpart of reallocated sectors.
	ScsiGrownDefects *uint64 `json:"scsi_grown_defect_list"`
}

// SmartAttribute is one row of an ATA disk's SMART table.
type SmartAttribute struct {
	ID  int `json:"id"`
	Raw struct {
		Value  uint64 `json:"value"`
		String string `json:"string"`
	} `json:"raw"`
}

// NvmeHealth is the part of the NVMe health log that says whether the disk is
// wearing out or failing.
type NvmeHealth struct {
	CriticalWarning         int    `json:"critical_warning"`
	AvailableSpare          int    `json:"available_spare"`
	AvailableSpareThreshold int    `json:"available_spare_threshold"`
	PercentageUsed          int    `json:"percentage_used"`
	MediaErrors             uint64 `json:"media_errors"`
}
