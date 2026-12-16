本目录用于存放构建时压缩后的节点代理二进制（*.gz）。

`make build` 会交叉编译 linux/amd64、linux/arm64 的 vmworks-agent，
用 gzip 压缩后拷贝到这里，再由 go:embed 打包进服务端单文件。

仓库中只保留这个说明文件，因此开发模式下该目录为空，
服务端仍可正常编译运行，只是 /dl/ 下载接口不可用。
