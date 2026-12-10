module github.com/genaforvena/bssh

go 1.26.3

require (
	github.com/go-git/go-billy/v5 v5.9.2
	github.com/hanwen/go-fuse/v2 v2.12.1
	github.com/pkg/sftp v1.13.13
	github.com/willscott/go-nfs v0.1.0
	github.com/willscott/go-nfs-client v0.0.0-20261119163802-435f28074572
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
	mvdan.cc/sh/v3 v3.15.0
)

require (
	github.com/cyphar/filepath-securejoin v0.6.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/hashicorp/golang-lru/v2 v2.0.7 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/rasky/go-xdr v0.0.0-20170124162913-1a41d1a06c93 // indirect
	golang.org/x/crypto v0.54.0 // indirect
)

replace mvdan.cc/sh/v3 => ./shellquirk/mvdan
