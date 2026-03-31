package main

import (
	"fmt"
	"io/ioutil"
	"os"
	"time"

	"github.com/jyk1987/es"
	"github.com/jyk1987/es/data"
	"github.com/jyk1987/es/tool"
)

func main() {
	// 初始化ES
	err := es.InitES("cmd/node1/esconfig/es.yml")
	if err != nil {
		fmt.Printf("初始化ES失败: %v\n", err)
		return
	}

	// 测试文件传输
	testFileTransfer()
}

func testFileTransfer() {
	fmt.Println("开始测试文件传输...")

	// 创建测试文件
	testFileName := "test_file.txt"
	testFileContent := "这是一个测试文件，用于测试文件传输功能。\n" + 
		"文件内容可以是任意的，这里只是为了测试文件传输的完整性。\n"
	
	// 写入测试文件
	err := ioutil.WriteFile(testFileName, []byte(testFileContent), 0644)
	if err != nil {
		fmt.Printf("创建测试文件失败: %v\n", err)
		return
	}
	defer os.Remove(testFileName)

	// 读取测试文件
	fileData, err := ioutil.ReadFile(testFileName)
	if err != nil {
		fmt.Printf("读取测试文件失败: %v\n", err)
		return
	}

	fmt.Printf("测试文件大小: %d 字节\n", len(fileData))

	// 开始文件传输
	resp, err := es.StartFileTransfer("node1", "test.service", testFileName, int64(len(fileData)))
	if err != nil {
		fmt.Printf("开始文件传输失败: %v\n", err)
		return
	}

	fmt.Printf("文件传输开始成功，文件ID: %s\n", resp.FileID)

	// 分割文件为分片
	chunks := tool.SplitFile(fileData)
	fmt.Printf("文件分割为 %d 个分片\n", len(chunks))

	// 传输每个分片
	for i, chunk := range chunks {
		resp, err := es.TransferFileChunk("node1", "test.service", chunk)
		if err != nil {
			fmt.Printf("传输分片 %d 失败: %v\n", i, err)
			return
		}
		fmt.Printf("传输分片 %d 成功: %s\n", i, resp.Message)
		
		// 模拟网络延迟
		time.Sleep(100 * time.Millisecond)
	}

	// 完成文件传输
	resp, err = es.CompleteFileTransfer("node1", "test.service", resp.FileID)
	if err != nil {
		fmt.Printf("完成文件传输失败: %v\n", err)
		return
	}

	fmt.Printf("文件传输完成成功: %s\n", resp.Message)
	fmt.Println("文件传输测试完成！")
}
