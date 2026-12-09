package dto

// BeforeUploadFileRequest 是预上传检查接口的请求参数。
type BeforeUploadFileRequest struct {
	FileName   string `json:"file_name" binding:"required"`   // 文件名。
	ChunkCount int    `json:"chunk_count" binding:"required"` // 分片总数。
	ChunkSize  int    `json:"chunk_size" binding:"required"`  // 单个分片大小（字节）。
	FileHash   string `json:"file_hash" binding:"required"`   // 文件内容哈希。
	FolderId   string `json:"folder_id,omitempty"`            // 目标文件夹 ID，空表示根目录。
	FileSize   int64  `json:"file_size" binding:"required"`   // 文件总大小（字节）。
}

// FileInfo 是下载接口返回的文件信息。
type FileInfo struct {
	FileName string `json:"file_name"` // 下载文件名。
	FilePath string `json:"-"`         // 服务端物理文件路径，不返回给客户端。
}

// BeforeUploadResult 预上传检查结果。
type BeforeUploadResult struct {
	UploadID string `json:"upload_id,omitempty"` // 需要上传时返回的临时上传会话 ID，秒传时为空。
	FileKey  string `json:"file_key,omitempty"`  // 秒传命中时返回的逻辑文件 Key。
}
