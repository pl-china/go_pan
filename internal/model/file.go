package model

const (
	FileTypeFolder   int32 = 1 // 文件夹。
	FileTypeFile     int32 = 2 // 文件。
	FileStatusNormal int16 = 1 // 正常状态。
)

// GoPanFile 是用户看到的逻辑文件或文件夹记录。
type GoPanFile struct {
	FID         string       `gorm:"column:fid;primaryKey" json:"fid"`                  // 文件记录的 ID。
	OwnerID     string       `gorm:"column:owner_id" json:"-"`                          // 文件所属用户 ID。
	FileType    int32        `gorm:"column:file_type" json:"file_type"`                 // 条目类型：1 文件夹，2 文件。
	FileKey     string       `gorm:"column:file_key;uniqueIndex" json:"file_key"`       // 对外暴露的唯一文件键。
	Name        string       `gorm:"column:name" json:"name"`                           // 用户看到的文件名。
	Ext         *string      `gorm:"column:ext" json:"ext,omitempty"`                   // 文件扩展名，可为空。
	ContentID   string       `gorm:"column:content_id" json:"-"`                        // 关联物理内容记录的 ID。
	MimeType    *string      `gorm:"column:mime_type" json:"mime_type,omitempty"`       // MIME 类型，可为空。
	SizeBytes   int64        `gorm:"column:size_bytes" json:"size_bytes"`               // 文件大小（字节）。
	IsStarred   bool         `gorm:"column:is_starred" json:"is_starred"`               // 是否已收藏。
	FileStatus  int16        `gorm:"column:file_status" json:"file_status"`             // 状态：1 正常，0 回收站，-1 已彻底删除。
	Version     int32        `gorm:"column:version" json:"version"`                     // 文件版本号，从 1 开始。
	CreatedTime int64        `gorm:"column:created_time" json:"created_time"`           // 创建时间，Unix 毫秒时间戳。
	UpdatedTime int64        `gorm:"column:updated_time" json:"updated_time"`           // 更新时间，Unix 毫秒时间戳。
	DeletedTime *int64       `gorm:"column:deleted_time" json:"deleted_time,omitempty"` // 移入回收站时间，NULL 表示未删除。
	PurgedTime  *int64       `gorm:"column:purged_time" json:"purged_time,omitempty"`   // 彻底删除时间，NULL 表示未彻底删除。
	ParentID    *string      `gorm:"column:parent_id" json:"parent_id,omitempty"`       // 父文件夹 FID，NULL 表示根目录。
	FileContent *FileContent `gorm:"foreignKey:content_id;references:id"`               // 该逻辑文件引用的物理内容。
}

// TableName 指定逻辑文件表的表名。
func (GoPanFile) TableName() string {
	return "file.file"
}

// FileContent 是物理文件内容记录，同一份内容可被多个逻辑文件引用。
type FileContent struct {
	ID          string  `gorm:"column:id;primaryKey" json:"-"`         // 物理内容记录的内部主键。
	FileHash    string  `gorm:"column:file_hash;uniqueIndex" json:"-"` // 文件内容哈希，用于去重。
	SizeBytes   int64   `gorm:"column:size_bytes" json:"-"`            // 物理内容大小（字节）。
	StorageType string  `gorm:"column:storage_type" json:"-"`          // 存储类型，如 local、oss、s3、minio。
	Bucket      *string `gorm:"column:bucket" json:"-"`                // 云存储桶名，本地存储可为空。
	ObjectKey   string  `gorm:"column:object_key" json:"-"`            // 物理对象的路径或对象键。
	MimeType    *string `gorm:"column:mime_type" json:"-"`             // 内容的 MIME 类型，可为空。
	RefCount    int32   `gorm:"column:ref_count" json:"-"`             // 引用该物理内容的逻辑文件数量。
	CreatedTime int64   `gorm:"column:created_time" json:"-"`          // 记录创建时间，Unix 毫秒时间戳。
}

// TableName 指定物理内容表的表名。
func (FileContent) TableName() string {
	return "file.file_content"
}
