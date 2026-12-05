# ttmgr

A Go command-line tool to search Ravensburger's tiptoi audio catalogue and copy GME files to a mounted tiptoi device. Linux only (mount detection uses `/proc/self/mountinfo`).

## Build

```sh
go build -o ttmgr .
```

## Usage

```sh
./ttmgr status
./ttmgr list
./ttmgr find Buchstaben
```

Select a numbered result to download and copy it. Existing files are never overwritten. The default mount point is `/media/$USER/tiptoi`; specify another before the command with `-mount /path/to/mount`. Mount the device separately before running `find` or `list`, and safely eject it before disconnecting.
