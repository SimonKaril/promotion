### 用户服务##

#### 生成服务代码
```
    goctl rpc protoc promotion.proto --go_out=./types --go-grpc_out=./types --zrpc_out=. --style goZero
```
#### 生成Dockerfile
```
    goctl docker --go promotion.go --exe promotion
```

#### model 生成
```
gentool -dsn "root:tRyf6U58C1EI@tcp(192.168.86.179:3306)/cash_sys?charset=utf8mb4&parseTime=true" -tables "promotion"  -onlyModel
```