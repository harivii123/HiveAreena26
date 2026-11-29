module github.com/harivii123/HiveAreena26

go 1.26.0

require (
	github.com/gorilla/websocket v1.5.3
	github.com/hivehelsinki/hive-arena v0.0.0
)

// The game engine: the untouched copy of the official repository
replace github.com/hivehelsinki/hive-arena => ./gameHostRepo
