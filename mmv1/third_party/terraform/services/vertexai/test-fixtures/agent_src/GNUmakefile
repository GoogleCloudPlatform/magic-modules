
.PHONY: all

all: package

package:
	env COPYFILE_DISABLE=1 tar -czvf ../agent_src.tar.gz Dockerfile requirements.txt *.py
