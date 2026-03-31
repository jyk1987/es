package tool

import (
	"bytes"
	"errors"
	"fmt"
	"time"
	"github.com/jyk1987/es/data"
	"github.com/jyk1987/es/log"
	"github.com/modern-go/reflect2"
	"github.com/vmihailenco/msgpack/v5"
	"reflect"
)

var _Codec = new(MsgpackCodec)
var _FastCodec = new(FastCodec)

// MsgpackCodec uses messagepack marshaler and unmarshaler.
type MsgpackCodec struct{}

// Encode encodes an object into slice of bytes.
func (c MsgpackCodec) Encode(i interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	// enc.UseJSONTag(true)
	err := enc.Encode(i)
	return buf.Bytes(), err
}

// Decode decodes an object from slice of bytes.
func (c MsgpackCodec) Decode(data []byte, i interface{}) error {
	dec := msgpack.NewDecoder(bytes.NewReader(data))
	// dec.UseJSONTag(true)
	err := dec.Decode(i)
	return err
}

// FastCodec 高效编解码器，针对大文件优化
type FastCodec struct{}

// Encode 优化的编码方法，针对大文件
func (c FastCodec) Encode(i interface{}) ([]byte, error) {
	// 对于FileChunk类型，直接使用更高效的编码方式
	if chunk, ok := i.(*data.FileChunk); ok {
		// 对于文件分片，只序列化元数据，数据部分直接传输
		return msgpack.Marshal(map[string]interface{}{
			"FileID":      chunk.FileID,
			"ChunkID":     chunk.ChunkID,
			"TotalChunks": chunk.TotalChunks,
			"Data":        chunk.Data,
			"IsLast":      chunk.IsLast,
		})
	}
	// 其他类型使用默认的msgpack编码
	return msgpack.Marshal(i)
}

// Decode 优化的解码方法，针对大文件
func (c FastCodec) Decode(data []byte, i interface{}) error {
	return msgpack.Unmarshal(data, i)
}

func EncodeData(data interface{}) ([]byte, error) {
	// 对于FileChunk类型，使用FastCodec
	if _, ok := data.(*data.FileChunk); ok {
		return _FastCodec.Encode(data)
	}
	return _Codec.Encode(data)
}
func EncodeDataByType(typeValue reflect.Value) ([]byte, error) {
	i := typeValue.Interface()
	if typeValue.Type().String() == "error" && !typeValue.IsNil() {
		e, ok := i.(error)
		if !ok {
			return nil, errors.New("转换错误类型失败")
		}
		ec := e.Error()
		i = ec
		log.Log.Debug("转换错误类型，内容：", ec)
	}
	// 对于FileChunk类型，使用FastCodec
	if _, ok := i.(*data.FileChunk); ok {
		return _FastCodec.Encode(i)
	}
	return _Codec.Encode(i)
}

func DecodeData(data []byte, i interface{}) error {
	return _Codec.Decode(data, i)
}
func DecodeDataByType(data []byte, t reflect.Type) (interface{}, error) {
	i := reflect2.Type2(t).New()
	err := DecodeData(data, i)
	if err != nil {
		return nil, err
	}
	i = reflect.ValueOf(i).Elem().Interface()
	return i, nil
}

// ChunkSize 分片大小（默认1MB）
const ChunkSize = 1024 * 1024

// SplitFile 分割文件为多个分片
func SplitFile(data []byte) []*data.FileChunk {
	if len(data) == 0 {
		return nil
	}
	
	totalChunks := (len(data) + ChunkSize - 1) / ChunkSize
	chunks := make([]*data.FileChunk, 0, totalChunks)
	
	fileID := generateFileID()
	
	for i := 0; i < totalChunks; i++ {
		start := i * ChunkSize
		end := start + ChunkSize
		if end > len(data) {
			end = len(data)
		}
		
		chunk := &data.FileChunk{
			FileID:      fileID,
			ChunkID:     i,
			TotalChunks: totalChunks,
			Data:        data[start:end],
			IsLast:      i == totalChunks-1,
		}
		chunks = append(chunks, chunk)
	}
	
	return chunks
}

// MergeChunks 合并分片为完整文件
func MergeChunks(chunks []*data.FileChunk) ([]byte, error) {
	if len(chunks) == 0 {
		return nil, nil
	}
	
	// 按ChunkID排序
	for i := 0; i < len(chunks); i++ {
		for j := i + 1; j < len(chunks); j++ {
			if chunks[i].ChunkID > chunks[j].ChunkID {
				chunks[i], chunks[j] = chunks[j], chunks[i]
			}
		}
	}
	
	// 计算总大小
	totalSize := 0
	for _, chunk := range chunks {
		totalSize += len(chunk.Data)
	}
	
	// 合并数据
	result := make([]byte, totalSize)
	offset := 0
	for _, chunk := range chunks {
		copy(result[offset:], chunk.Data)
		offset += len(chunk.Data)
	}
	
	return result, nil
}

// generateFileID 生成文件唯一标识
func generateFileID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}
