package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"sync"
	"time"
)

type Server interface {
	Address() string
	isAlive() bool
	Serve(rw http.ResponseWriter, req *http.Request)
}

type simpleServer struct {
	addr  string
	host  string
	proxy *httputil.ReverseProxy
}

func newsimpleServer(addr string) *simpleServer {
	serverUrl, err := url.Parse(addr)
	handleErr(err)

	host := serverUrl.Host
	if serverUrl.Port() == "" {
		if serverUrl.Scheme == "https" {
			host = net.JoinHostPort(serverUrl.Hostname(), "443")
		} else {
			host = net.JoinHostPort(serverUrl.Hostname(), "80")
		}
	}

	proxy := httputil.NewSingleHostReverseProxy(serverUrl)
	director := proxy.Director
	proxy.Director = func(r *http.Request) {
		director(r)
		r.Host = serverUrl.Host // send the upstream's Host header, not localhost:8080
	}

	return &simpleServer{
		addr:  addr,
		host:  host,
		proxy: proxy,
	}
}

type LoadBalancer struct {
	port            string
	roundRobinCount int
	mu              sync.Mutex
	servers         []Server
}

func newLoadBalancer(port string, servers []Server) *LoadBalancer {
	return &LoadBalancer{
		port:            port,
		roundRobinCount: 0,
		servers:         servers,
	}
}

func handleErr(err error) {
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}
}

func (s *simpleServer) Address() string {
	return s.addr
}

func (s *simpleServer) isAlive() bool {
	conn, err := net.DialTimeout("tcp", s.host, 500*time.Millisecond)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

func (s *simpleServer) Serve(rw http.ResponseWriter, req *http.Request) {
	s.proxy.ServeHTTP(rw, req)
}

// getNextAvailableServer returns the next alive server in round-robin order,
// or nil if every server is down.
func (lb *LoadBalancer) getNextAvailableServer() Server {
	for range lb.servers {
		lb.mu.Lock()
		server := lb.servers[lb.roundRobinCount%len(lb.servers)]
		lb.roundRobinCount++
		lb.mu.Unlock()
		if server.isAlive() {
			return server
		}
	}
	return nil
}

func (lb *LoadBalancer) getServeProxy(rw http.ResponseWriter, req *http.Request) {
	targetServer := lb.getNextAvailableServer()
	if targetServer == nil {
		http.Error(rw, "no available servers", http.StatusServiceUnavailable)
		return
	}
	fmt.Printf("Forwarding request to address: %q\n", targetServer.Address())
	targetServer.Serve(rw, req)
}

func main() {
	servers := []Server{
		newsimpleServer("https://www.facebook.com"),
		newsimpleServer("https://www.google.com"),
		newsimpleServer("https://www.youtube.com"),
	}
	lb := newLoadBalancer("8080", servers)
	handleRedirect := func(rw http.ResponseWriter, req *http.Request) {
		lb.getServeProxy(rw, req)
	}
	http.HandleFunc("/", handleRedirect)
	fmt.Printf("Load Balancer started at :%s\n", lb.port)
	handleErr(http.ListenAndServe(":"+lb.port, nil))
}
