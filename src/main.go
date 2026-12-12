package main

import (
	"net/http/httputil"
	"net/url"
)

type simpleServer struct {
	addr  string
	proxy *httputil.ReverseProxy
}

func newsimpleServer(addr string) *simpleServer {
	serverUrl, err := url.Parse(addr)
}
