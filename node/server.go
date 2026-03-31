// Package node
// 文件包括本地服务（服务节点）的所有注册服务和远程调用本地服务的相应处理方法
package node

import (
	"context"
	"fmt"
	"sync"
	"github.com/jyk1987/es/data"
	"github.com/jyk1987/es/log"
	"github.com/jyk1987/es/tool"
	"github.com/rcrowley/go-metrics"
	"github.com/smallnest/rpcx/server"
	"github.com/smallnest/rpcx/serverplugin"
	"os"
	"strings"
	"time"
)

// _ExecuteService 执行（本地）服务
func _ExecuteService(request *data.Request) (*data.Result, error) {
	// 获取服务
	s := getService(request.Path)
	if s == nil {
		return nil, fmt.Errorf("服务没有找到,path:%v", request.Path)
	}
	// 获取方法
	m := s.GetMethod(request.Method)
	if m == nil {
		return nil, fmt.Errorf("方法没有找到,path:%v,method:%v", request.Path, request.Method)
	}
	// 执行方法
	return m.Execute(request)
}

// ESNode rpcx暴露的服务
type ESNode int

// RpcGetInfoFuncName 获取节点信息
const RpcGetInfoFuncName = "GetInfo"

// RpcExecuteFuncName 执行服务
const RpcExecuteFuncName = "Execute"

// Execute 执行服务
func (*ESNode) Execute(ctx context.Context, request *data.Request, result *data.Result) error {
	r, err := _ExecuteService(request)
	if err != nil {
		return err
	}
	result.SetData(r.GetData())
	return nil
}

// GetInfo 获取信息
func (*ESNode) GetInfo(ctx context.Context, request *data.Request, result *data.Result) error {
	result.NodeINfo = GetLocalNodeInfo()
	return nil
}

// 存储正在传输的文件分片
var fileChunksCache = make(map[string][]*data.FileChunk)
var fileChunksCacheLock sync.RWMutex

// StartFileTransfer 开始文件传输
func (*ESNode) StartFileTransfer(ctx context.Context, req *data.FileTransferRequest, resp *data.FileTransferResponse) error {
	if req == nil {
		resp.Success = false
		resp.Message = "请求参数为空"
		log.Log.Error("StartFileTransfer: 请求参数为空")
		return nil
	}
	
	if req.FileID == "" {
		resp.Success = false
		resp.Message = "文件ID不能为空"
		log.Log.Error("StartFileTransfer: 文件ID不能为空")
		return nil
	}
	
	if req.FileName == "" {
		resp.Success = false
		resp.Message = "文件名不能为空"
		log.Log.Error("StartFileTransfer: 文件名不能为空")
		return nil
	}
	
	if req.FileSize <= 0 {
		resp.Success = false
		resp.Message = "文件大小必须大于0"
		log.Log.Error("StartFileTransfer: 文件大小必须大于0")
		return nil
	}
	
	// 初始化文件分片缓存
	fileChunksCacheLock.Lock()
	fileChunksCache[req.FileID] = make([]*data.FileChunk, 0)
	fileChunksCacheLock.Unlock()
	
	resp.FileID = req.FileID
	resp.Success = true
	resp.Message = "文件传输开始"
	log.Log.Infof("StartFileTransfer: 文件传输开始，文件ID: %s, 文件名: %s, 文件大小: %d 字节", req.FileID, req.FileName, req.FileSize)
	return nil
}

// TransferFileChunk 传输文件分片
func (*ESNode) TransferFileChunk(ctx context.Context, chunk *data.FileChunk, resp *data.FileTransferResponse) error {
	if chunk == nil {
		resp.Success = false
		resp.Message = "文件分片为空"
		log.Log.Error("TransferFileChunk: 文件分片为空")
		return nil
	}
	
	if chunk.FileID == "" {
		resp.Success = false
		resp.Message = "文件ID不能为空"
		log.Log.Error("TransferFileChunk: 文件ID不能为空")
		return nil
	}
	
	if chunk.ChunkID < 0 {
		resp.Success = false
		resp.Message = "分片ID不能为负数"
		log.Log.Error("TransferFileChunk: 分片ID不能为负数")
		return nil
	}
	
	if chunk.TotalChunks <= 0 {
		resp.Success = false
		resp.Message = "总分片数必须大于0"
		log.Log.Error("TransferFileChunk: 总分片数必须大于0")
		return nil
	}
	
	fileChunksCacheLock.Lock()
	defer fileChunksCacheLock.Unlock()
	
	// 检查文件是否已开始传输
	chunks, ok := fileChunksCache[chunk.FileID]
	if !ok {
		chunks = make([]*data.FileChunk, 0)
		fileChunksCache[chunk.FileID] = chunks
		log.Log.Warnf("TransferFileChunk: 文件 %s 未开始传输，已自动初始化", chunk.FileID)
	}
	
	// 存储分片
	chunks = append(chunks, chunk)
	fileChunksCache[chunk.FileID] = chunks
	
	resp.FileID = chunk.FileID
	resp.Success = true
	resp.Message = fmt.Sprintf("分片 %d 接收成功", chunk.ChunkID)
	
	log.Log.Debugf("TransferFileChunk: 分片接收成功，文件ID: %s, 分片ID: %d, 总分片数: %d, 分片大小: %d 字节", 
		chunk.FileID, chunk.ChunkID, chunk.TotalChunks, len(chunk.Data))
	
	// 检查是否是最后一个分片
	if chunk.IsLast {
		log.Log.Infof("TransferFileChunk: 收到文件 %s 的最后一个分片", chunk.FileID)
	}
	
	return nil
}

// CompleteFileTransfer 完成文件传输
func (*ESNode) CompleteFileTransfer(ctx context.Context, req *data.FileTransferRequest, resp *data.FileTransferResponse) error {
	if req == nil {
		resp.Success = false
		resp.Message = "请求参数为空"
		log.Log.Error("CompleteFileTransfer: 请求参数为空")
		return nil
	}
	
	if req.FileID == "" {
		resp.Success = false
		resp.Message = "文件ID不能为空"
		log.Log.Error("CompleteFileTransfer: 文件ID不能为空")
		return nil
	}
	
	fileChunksCacheLock.Lock()
	chunks, ok := fileChunksCache[req.FileID]
	if !ok {
		fileChunksCacheLock.Unlock()
		resp.FileID = req.FileID
		resp.Success = false
		resp.Message = "文件分片不存在"
		log.Log.Errorf("CompleteFileTransfer: 文件 %s 的分片不存在", req.FileID)
		return nil
	}
	
	if len(chunks) == 0 {
		// 移除缓存
		delete(fileChunksCache, req.FileID)
		fileChunksCacheLock.Unlock()
		resp.FileID = req.FileID
		resp.Success = false
		resp.Message = "文件分片为空"
		log.Log.Errorf("CompleteFileTransfer: 文件 %s 的分片为空", req.FileID)
		return nil
	}
	
	// 移除缓存
	delete(fileChunksCache, req.FileID)
	fileChunksCacheLock.Unlock()
	
	// 合并分片
	log.Log.Infof("CompleteFileTransfer: 开始合并文件 %s 的分片，共 %d 个分片", req.FileID, len(chunks))
	fileData, err := tool.MergeChunks(chunks)
	if err != nil {
		resp.FileID = req.FileID
		resp.Success = false
		resp.Message = "文件合并失败: " + err.Error()
		log.Log.Errorf("CompleteFileTransfer: 文件 %s 合并失败: %v", req.FileID, err)
		return nil
	}
	
	// 这里可以添加文件保存逻辑
	log.Log.Infof("CompleteFileTransfer: 文件传输完成，文件ID: %s, 大小: %d 字节, 分片数: %d", req.FileID, len(fileData), len(chunks))
	
	resp.FileID = req.FileID
	resp.Success = true
	resp.Message = "文件传输完成"
	return nil
}

// InitESConfig 初始化rpc服务端
func InitESConfig(configFile ...string) error {
	cfg, e := data.GetConfig(configFile...)
	if e != nil {
		return e
	}
	_Config = cfg
	os.Setenv("ETCDCTL_API", "3")
	return nil
}

func StartNodeServer() {
	cfg := GetNodeConfig()
	s := server.NewServer()
	e := addRegistryPlugin(s)
	if e != nil {
		log.Log.Errorf("Etcd Register error:%v", e.Error())
		return
	}
	e = s.RegisterName(cfg.Name, new(ESNode), "")
	if e != nil {
		log.Log.Errorf("ESNode Register error:%v", e.Error())
		return
	}
	for {
		log.Log.Info("ESNode starting...")
		e = s.Serve("tcp", fmt.Sprintf("0.0.0.0:%v", cfg.Port))
		if e != nil {
			log.Log.Error("ESNode start fail:", e)
		}
		log.Log.Infof("wait 30 seconds reconnecting.")
		time.Sleep(time.Second * 30)
	}
}

func addRegistryPlugin(s *server.Server) error {
	cfg := GetNodeConfig()
	var endpoint string
	if len(cfg.Endpoint) > 0 {
		endpoint = fmt.Sprintf("tcp@%v", cfg.Endpoint)
	} else {
		local, _ := tool.GetOutBoundIP()
		endpoint = fmt.Sprintf("tcp@%v:%v", local, GetNodeConfig().Port)
	}
	consul := GetNodeConfig().Consul
	if len(consul) == 0 || len(strings.Split(consul, ":")) != 2 {
		return fmt.Errorf("consul address format error:%v", consul)
	}
	r := &serverplugin.ConsulRegisterPlugin{
		ServiceAddress: endpoint,
		ConsulServers:  []string{consul},
		BasePath:       data.DiscoverBasePath,
		Metrics:        metrics.NewRegistry(),
		UpdateInterval: time.Second * 11,
	}
BEGINCONNECT:
	err := r.Start()
	if err != nil {
		log.Log.Errorf("Consul connect error:%v:%v", consul, err.Error())
		time.Sleep(time.Second * 11)
		goto BEGINCONNECT
	}
	log.Log.Infof("Consul %v connected.", consul)
	s.Plugins.Add(r)
	return nil
}
