package models

type BeforeUploadFileRequest struct {
	FileName   string `json:"file_name" binding:"required"`
	ChunkCount int    `json:"chunk_count" binding:"required"`
	ChunkSize  int    `json:"chunk_size" binding:"required"`
	FileHash   string `json:"file_hash" binding:"required"`
	FolderId   string `json:"folder_id,omitempty"`
	FileSize   int64  `json:"file_size" binding:"required"`
}
type FileInfo struct {
	FileName string `json:"file_name"` // 下载文件名。
	FilePath string `json:"-"`         // 服务端物理文件路径，不返回给客户端。
}

// BeforeUploadResult 预上传检查结果。
type BeforeUploadResult struct {
	UploadID string `json:"upload_id,omitempty"` // 需要上传时返回的临时上传会话 ID，秒传时为空。
	FileKey  string `json:"file_key,omitempty"`  // 秒传命中时返回的逻辑文件 Key。
}
