CC := gcc
PREFIX ?= /usr/local
.PHONY: all clean

all: build test

build: main.o util.o
	$(CC) -o app main.o util.o

%.o: %.c
	$(CC) -c $< -o $@

test:
	./run_tests.sh

clean:
	rm -f *.o app
