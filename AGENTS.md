# AGENTS.md
## 1.  项目基础信息
- 技术栈:go1.27+vue3+gorm
- go根目录是C:\\go\\go1.27.4
## 2. 项目目录
- repositories 操作数据库
- controllers 对外http接口
- models 公用的结构体
- services 业务逻辑实现
## 3. 代码要求
- gorm使用泛型接口 
- id生成都使用xid
- 方法需要有注释说明用途和字段含义
- 尽量使用兼容各个数据库的sql方式,少使用各个数据库方言差异大的语句