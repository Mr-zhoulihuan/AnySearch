//go:build windows

package windows

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
	"unsafe"

	syswin "golang.org/x/sys/windows"
)

var ErrUSNNotImplemented = errors.New("USN journal implementation is not available yet")
var ErrUSNRequiresElevation = errors.New("NTFS USN/MFT 索引需要管理员权限运行")

const (
	fsctlEnumUSNData    = (0x00000009 << 16) | (0 << 14) | (44 << 2) | 3
	fsctlReadUSNJournal = (0x00000009 << 16) | (0 << 14) | (46 << 2) | 3
	fsctlQueryUSN       = (0x00000009 << 16) | (0 << 14) | (61 << 2) | 0

	fileAttributeDirectory = 0x00000010
	minUSNRecordSize       = 60
	defaultOutBufferSize   = 1 << 20
	usnReasonDataOverwrite = 0x00000001
	usnReasonDataExtend    = 0x00000002
	usnReasonDataTruncate  = 0x00000004
	usnReasonFileCreate    = 0x00000100
	usnReasonFileDelete    = 0x00000200
	usnReasonRenameOldName = 0x00001000
	usnReasonRenameNewName = 0x00002000
	usnReasonBasicInfo     = 0x00008000
)

type JournalState struct {
	JournalID uint64 `json:"journalId"`
	FirstUSN  int64  `json:"firstUsn"`
	NextUSN   int64  `json:"nextUsn"`
	MaxUSN    int64  `json:"maxUsn"`
}

type EnumerateProgress struct {
	BatchIndex              int    `json:"batchIndex"`
	BatchRecords            int    `json:"batchRecords"`
	TotalRecords            int    `json:"totalRecords"`
	NextFileReferenceNumber uint64 `json:"nextFileReferenceNumber"`
}

type Record struct {
	FRN       uint64 `json:"frn"`
	ParentFRN uint64 `json:"parentFrn"`
	USN       int64  `json:"usn"`
	Reason    uint32 `json:"reason"`
	Name      string `json:"name"`
	IsDir     bool   `json:"isDir"`
}

func (r Record) HasAnyReason(mask uint32) bool {
	return r.Reason&mask != 0
}

func (r Record) IsDeleteEvent() bool {
	return r.HasAnyReason(usnReasonFileDelete | usnReasonRenameOldName)
}

func (r Record) IsCreateOrUpdateEvent() bool {
	return r.HasAnyReason(usnReasonFileCreate | usnReasonRenameNewName | usnReasonDataOverwrite | usnReasonDataExtend | usnReasonDataTruncate | usnReasonBasicInfo)
}

type Journal interface {
	Query(root string) (JournalState, error)
	Enumerate(root string, progress func(EnumerateProgress)) ([]Record, error)
	Read(root string, startUSN int64) ([]Record, JournalState, error)
}

type NativeJournal struct{}

type usnJournalDataV0 struct {
	UsnJournalID    uint64
	FirstUsn        int64
	NextUsn         int64
	LowestValidUsn  int64
	MaxUsn          int64
	MaximumSize     uint64
	AllocationDelta uint64
}

type mftEnumDataV0 struct {
	StartFileReferenceNumber uint64
	LowUsn                   int64
	HighUsn                  int64
}

type readUSNJournalDataV0 struct {
	StartUsn          int64
	ReasonMask        uint32
	ReturnOnlyOnClose uint32
	Timeout           uint64
	BytesToWaitFor    uint64
	UsnJournalID      uint64
}

func NewNativeJournal() *NativeJournal {
	return &NativeJournal{}
}

func (j *NativeJournal) Query(root string) (JournalState, error) {
	handle, err := openVolume(root)
	if err != nil {
		return JournalState{}, err
	}
	defer syswin.CloseHandle(handle)

	var raw usnJournalDataV0
	var returned uint32
	err = syswin.DeviceIoControl(
		handle,
		fsctlQueryUSN,
		nil,
		0,
		(*byte)(unsafe.Pointer(&raw)),
		uint32(unsafe.Sizeof(raw)),
		&returned,
		nil,
	)
	if err != nil {
		return JournalState{}, err
	}

	return JournalState{
		JournalID: raw.UsnJournalID,
		FirstUSN:  raw.FirstUsn,
		NextUSN:   raw.NextUsn,
		MaxUSN:    raw.MaxUsn,
	}, nil
}

/*
Enumerate 通过 FSCTL_ENUM_USN_DATA 枚举指定 NTFS 卷上的所有 MFT 记录，实现快速全量文件扫描。

实现原理：
1. 打开卷设备（\\.\C: 等），获取内核级卷句柄
2. 调用 FSCTL_QUERY_USN_JOURNAL 查询当前 Journal 状态（获取 NextUSN）
3. 构造 MFT_ENUM_DATA 结构体，设置 StartFileReferenceNumber=0（从头开始）、HighUsn=NextUSN（到最新）
4. 循环调用 DeviceIoControl(FSCTL_ENUM_USN_DATA) 分批读取 MFT 记录：
  - 每次调用返回一批 USN_RECORD 变长记录 + 下一个文件引用号（StartFileReferenceNumber）
  - 将 StartFileReferenceNumber 写回输入结构体，继续读取下一批
  - 直到返回 ERROR_HANDLE_EOF（所有记录读取完毕）

5. 解析每一条 USN_RECORD 的原始字节，提取 FRN、ParentFRN、USN、文件名、属性等字段

为什么快：
- 直接读取 NTFS 的 MFT（主文件表）的 USN 条目，绕过文件系统驱动逐层遍历
- 一次 DeviceIoControl 调用可返回数百甚至上千条记录
- 内核态批量拷贝到用户态，上下文切换次数极少

权限要求：需以管理员权限运行，因为需要 GENERIC_READ|GENERIC_WRITE 打开卷设备
*/
func (j *NativeJournal) Enumerate(root string, progress func(EnumerateProgress)) ([]Record, error) {
	handle, err := openVolume(root)
	if err != nil {
		return nil, err
	}
	defer syswin.CloseHandle(handle)

	state, err := j.Query(root)
	if err != nil {
		return nil, err
	}

	input := mftEnumDataV0{
		StartFileReferenceNumber: 0,
		LowUsn:                   0,
		HighUsn:                  state.NextUSN,
	}
	output := make([]byte, defaultOutBufferSize)
	records := make([]Record, 0, 4096)
	batchIndex := 0

	for {
		var returned uint32
		err = syswin.DeviceIoControl(
			handle,
			fsctlEnumUSNData,
			(*byte)(unsafe.Pointer(&input)),
			uint32(unsafe.Sizeof(input)),
			&output[0],
			uint32(len(output)),
			&returned,
			nil,
		)
		if err != nil {
			if errors.Is(err, syswin.ERROR_HANDLE_EOF) {
				break
			}
			return nil, err
		}

		if returned < 8 {
			break
		}

		input.StartFileReferenceNumber = binary.LittleEndian.Uint64(output[:8])
		parsed := parseUSNRecords(output[8:returned])
		records = append(records, parsed...)
		batchIndex++
		if progress != nil {
			progress(EnumerateProgress{
				BatchIndex:              batchIndex,
				BatchRecords:            len(parsed),
				TotalRecords:            len(records),
				NextFileReferenceNumber: input.StartFileReferenceNumber,
			})
		}
	}

	return records, nil
}

func (j *NativeJournal) Read(root string, startUSN int64) ([]Record, JournalState, error) {
	handle, err := openVolume(root)
	if err != nil {
		return nil, JournalState{}, err
	}
	defer syswin.CloseHandle(handle)

	state, err := j.Query(root)
	if err != nil {
		return nil, JournalState{}, err
	}

	input := readUSNJournalDataV0{
		StartUsn:     startUSN,
		ReasonMask:   ^uint32(0),
		UsnJournalID: state.JournalID,
	}
	output := make([]byte, defaultOutBufferSize)
	var returned uint32
	err = syswin.DeviceIoControl(
		handle,
		fsctlReadUSNJournal,
		(*byte)(unsafe.Pointer(&input)),
		uint32(unsafe.Sizeof(input)),
		&output[0],
		uint32(len(output)),
		&returned,
		nil,
	)
	if err != nil {
		if errors.Is(err, syswin.ERROR_HANDLE_EOF) || errors.Is(err, syswin.ERROR_WRITE_PROTECT) {
			return nil, state, nil
		}
		return nil, JournalState{}, err
	}

	if returned < 8 {
		return nil, state, nil
	}

	state.NextUSN = int64(binary.LittleEndian.Uint64(output[:8]))
	records := parseUSNRecords(output[8:returned])
	return records, state, nil
}

func openVolume(root string) (syswin.Handle, error) {
	devicePath, err := volumeDevicePath(root)
	if err != nil {
		return 0, err
	}

	ptr, err := syswin.UTF16PtrFromString(devicePath)
	if err != nil {
		return 0, err
	}

	handle, err := syswin.CreateFile(
		ptr,
		syswin.GENERIC_READ|syswin.GENERIC_WRITE,
		syswin.FILE_SHARE_READ|syswin.FILE_SHARE_WRITE|syswin.FILE_SHARE_DELETE,
		nil,
		syswin.OPEN_EXISTING,
		0,
		0,
	)
	if err != nil {
		if errors.Is(err, syswin.ERROR_ACCESS_DENIED) {
			return 0, fmt.Errorf("%w: 无法打开卷 %s", ErrUSNRequiresElevation, root)
		}
		return 0, err
	}
	return handle, nil
}

func volumeDevicePath(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", fmt.Errorf("empty volume root")
	}
	root = strings.ReplaceAll(root, "/", `\`)
	if len(root) >= 2 && root[1] == ':' {
		return `\\.\` + strings.TrimRight(root, `\`), nil
	}
	return "", fmt.Errorf("unsupported volume root: %s", root)
}

func parseUSNRecords(data []byte) []Record {
	records := make([]Record, 0, 256)
	offset := 0

	for offset+minUSNRecordSize <= len(data) {
		recordLength := int(binary.LittleEndian.Uint32(data[offset : offset+4]))
		if recordLength < minUSNRecordSize || offset+recordLength > len(data) {
			break
		}

		recordBytes := data[offset : offset+recordLength]
		fileNameLength := int(binary.LittleEndian.Uint16(recordBytes[56:58]))
		fileNameOffset := int(binary.LittleEndian.Uint16(recordBytes[58:60]))
		if fileNameOffset+fileNameLength > len(recordBytes) || fileNameLength < 0 {
			offset += recordLength
			continue
		}

		name := decodeUTF16LE(recordBytes[fileNameOffset : fileNameOffset+fileNameLength])
		fileAttributes := binary.LittleEndian.Uint32(recordBytes[52:56])
		records = append(records, Record{
			FRN:       binary.LittleEndian.Uint64(recordBytes[8:16]),
			ParentFRN: binary.LittleEndian.Uint64(recordBytes[16:24]),
			USN:       int64(binary.LittleEndian.Uint64(recordBytes[24:32])),
			Reason:    binary.LittleEndian.Uint32(recordBytes[40:44]),
			Name:      name,
			IsDir:     fileAttributes&fileAttributeDirectory != 0,
		})

		offset += recordLength
	}

	return records
}

func decodeUTF16LE(data []byte) string {
	if len(data)%2 != 0 {
		data = data[:len(data)-1]
	}

	words := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		words = append(words, binary.LittleEndian.Uint16(data[i:i+2]))
	}
	return string(utf16.Decode(words))
}
