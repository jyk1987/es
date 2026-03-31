package es

import (
	"errors"
	"fmt"
	"time"
	"github.com/jyk1987/es/data"
	"github.com/jyk1987/es/log"
	"github.com/jyk1987/es/node"
)

// Reg 注册本地服务
func Reg(servicePath string, serviceInstance interface{}) {
	node.Reg(servicePath, serviceInstance)
}

// Call 调用服务
func Call(nodeName, path, method string, params ...interface{}) (*data.Result, error) {
	if node.GetNodeConfig() == nil {
		return nil, errors.New("conf not found")
	}
	r := &data.Request{
		NodeName: nodeName,
		Path:     path,
		Method:   method,
	}
	e := r.SetParameters(params...)
	if e != nil {
		return nil, e
	}
	return callServiceExecute(nodeName, path, method, params...)
}

// GetNodeInfo 获取节点信息
func GetNodeInfo(nodeName string) (*data.Result, error) {
	if node.GetNodeConfig() == nil {
		return nil, errors.New("conf not found")
	}
	return callServiceGetInfo(nodeName)
}

// InitES 初始化es
func InitES(configFile ...string) error {
	e := node.InitESConfig(configFile...)
	if e != nil {
		return e
	}
	return nil
}

// StartNode 启动服务节点，此方法为阻塞方法，地用后服务会启动，不会有返回
func StartNode() {
	cfg := node.GetNodeConfig()
	if cfg == nil || cfg.Port == 0 {
		return
	}
	log.Log.Info("Start ESNode")
	node.StartNodeServer()
}

// StartFileTransfer 开始文件传输
func StartFileTransfer(nodeName, path string, fileName string, fileSize int64) (*data.FileTransferResponse, error) {
	if node.GetNodeConfig() == nil {
		log.Log.Error("配置未初始化，无法开始文件传输")
		return nil, errors.New("conf not found")
	}
	
	if fileName == "" {
		log.Log.Error("文件名不能为空")
		return nil, errors.New("file name cannot be empty")
	}
	
	if fileSize <= 0 {
		log.Log.Error("文件大小必须大于0")
		return nil, errors.New("file size must be greater than 0")
	}
	
	req := &data.FileTransferRequest{
		FileID:   fmt.Sprintf("%d", time.Now().UnixNano()),
		FileName: fileName,
		FileSize: fileSize,
	}
	
	log.Log.Infof("开始文件传输，节点: %s, 路径: %s, 文件名: %s, 文件大小: %d 字节", nodeName, path, fileName, fileSize)
	
	resp, err := callFileTransferStart(nodeName, path, req)
	if err != nil {
		log.Log.Errorf("文件传输开始失败: %v", err)
		return nil, err
	}
	
	log.Log.Infof("文件传输开始成功，文件ID: %s", resp.FileID)
	return resp, nil
}

// TransferFileChunk 传输文件分片
func TransferFileChunk(nodeName, path string, chunk *data.FileChunk) (*data.FileTransferResponse, error) {
	if node.GetNodeConfig() == nil {
		log.Log.Error("配置未初始化，无法传输文件分片")
		return nil, errors.New("conf not found")
	}
	
	if chunk == nil {
		log.Log.Error("文件分片不能为空")
		return nil, errors.New("file chunk cannot be nil")
	}
	
	if chunk.FileID == "" {
		log.Log.Error("文件ID不能为空")
		return nil, errors.New("file ID cannot be empty")
	}
	
	if len(chunk.Data) == 0 && !chunk.IsLast {
		log.Log.Error("文件分片数据不能为空")
		return nil, errors.New("file chunk data cannot be empty")
	}
	
	log.Log.Debugf("传输文件分片，节点: %s, 路径: %s, 文件ID: %s, 分片ID: %d, 总分片数: %d, 分片大小: %d 字节", 
		nodeName, path, chunk.FileID, chunk.ChunkID, chunk.TotalChunks, len(chunk.Data))
	
	resp, err := callFileTransferChunk(nodeName, path, chunk)
	if err != nil {
		log.Log.Errorf("文件分片传输失败: %v", err)
		return nil, err
	}
	
	if !resp.Success {
		log.Log.Errorf("文件分片传输失败，服务端返回: %s", resp.Message)
		return resp, errors.New(resp.Message)
	}
	
	log.Log.Debugf("文件分片传输成功，文件ID: %s, 分片ID: %d", resp.FileID, chunk.ChunkID)
	return resp, nil
}

// CompleteFileTransfer 完成文件传输
func CompleteFileTransfer(nodeName, path, fileID string) (*data.FileTransferResponse, error) {
	if node.GetNodeConfig() == nil {
		log.Log.Error("配置未初始化，无法完成文件传输")
		return nil, errors.New("conf not found")
	}
	
	if fileID == "" {
		log.Log.Error("文件ID不能为空")
		return nil, errors.New("file ID cannot be empty")
	}
	
	log.Log.Infof("完成文件传输，节点: %s, 路径: %s, 文件ID: %s", nodeName, path, fileID)
	
	req := &data.FileTransferRequest{
		FileID: fileID,
	}
	
	resp, err := callFileTransferComplete(nodeName, path, req)
	if err != nil {
		log.Log.Errorf("文件传输完成失败: %v", err)
		return nil, err
	}
	
	if !resp.Success {
		log.Log.Errorf("文件传输完成失败，服务端返回: %s", resp.Message)
		return resp, errors.New(resp.Message)
	}
	
	log.Log.Infof("文件传输完成成功，文件ID: %s", resp.FileID)
	return resp, nil
}
