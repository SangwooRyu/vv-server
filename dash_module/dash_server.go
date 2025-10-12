package main

import (
	"log"
	"net"
	"net/http"
	"time"
)

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		next.ServeHTTP(w, r)

		log.Printf(
			"%s %s %s %s",
			r.Method,
			r.RequestURI,
			r.RemoteAddr,
			time.Since(start),
		)
	})
}

func ipSubnetWhitelistMiddleware(next http.Handler) http.Handler {
	allowedSubnetsCIDR := []string{
		"127.0.0.1/32",   // localhost
		"141.223.0.0/16", // 141.223.0.0 ~ 141.223.255.255
	}

	var allowedSubnets []*net.IPNet
	for _, cidr := range allowedSubnetsCIDR {
		_, subnet, err := net.ParseCIDR(cidr)
		if err != nil {
			log.Fatalf("Error parsing CIDR '%s': %v", cidr, err)
		}
		allowedSubnets = append(allowedSubnets, subnet)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ipStr, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		clientIP := net.ParseIP(ipStr)
		if clientIP == nil {
			http.Error(w, "Bad Request", http.StatusBadRequest)
			return
		}

		isAllowed := false
		for _, subnet := range allowedSubnets {
			if subnet.Contains(clientIP) {
				isAllowed = true
				break
			}
		}

		if !isAllowed {
			log.Printf("Forbidden request from IP: %s", clientIP)
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}

		// log.Printf("Allowed request from IP: %s", clientIP)
		next.ServeHTTP(w, r)
	})
}

func main() {
	corsMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")

			if r.Method == "OPTIONS" {
				w.WriteHeader(http.StatusOK)
				return
			}

			next.ServeHTTP(w, r)
		})
	}

	fs := http.FileServer(http.Dir("./static"))

	// handlerChain := loggingMiddleware(ipSubnetWhitelistMiddleware(corsMiddleware(fs)))
	handlerChain := ipSubnetWhitelistMiddleware(corsMiddleware(fs))
	http.Handle("/", handlerChain)

	log.Println("Listening on :9000...")
	err := http.ListenAndServe(":9000", nil)
	if err != nil {
		log.Fatal(err)
	}
}
