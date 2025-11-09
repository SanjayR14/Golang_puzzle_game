package main
import (
	"log"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true }, 
}
var (
	clients = make(map[*websocket.Conn]bool)
	mutex   = &sync.Mutex{}
)
var broadcast = make(chan []byte)
func handleConnections(w http.ResponseWriter, r *http.Request) {
	ws, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Error upgrading connection: %v", err)
		return
	}
	defer ws.Close()

	log.Printf("Client connected: %s\n", ws.RemoteAddr().String())
	mutex.Lock()
	clients[ws] = true
	mutex.Unlock()
	for {
		messageType, message, err := ws.ReadMessage()
		if err != nil {
			log.Printf("Error reading message from %s: %v", ws.RemoteAddr().String(), err)
			mutex.Lock()
			delete(clients, ws)
			mutex.Unlock()
			log.Printf("Client disconnected: %s\n", ws.RemoteAddr().String())
			break
		}
		if messageType == websocket.TextMessage {
			log.Printf("Received from %s: %s\n", ws.RemoteAddr().String(), string(message))
			broadcast <- message
		} else {
			log.Printf("Received non-text message type %d from %s", messageType, ws.RemoteAddr().String())
		}
	}
}
func handleMessages() {
	for {
		msg := <-broadcast
		mutex.Lock()
		for client := range clients {
			err := client.WriteMessage(websocket.TextMessage, msg)
			if err != nil {
				log.Printf("Error writing message to %s: %v", client.RemoteAddr().String(), err)
				client.Close()
				delete(clients, client)
			}
		}
		mutex.Unlock()
	}
}
func serveHome(w http.ResponseWriter, r *http.Request) {
	log.Println(r.URL)
	if r.URL.Path != "/" {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	http.ServeFile(w, r, "index.html")
}

func main() {
	port := "9999"
	http.HandleFunc("/", serveHome)          
	http.HandleFunc("/ws", handleConnections) 
	go handleMessages()
	log.Printf("Server started on :%s\n", port)
	log.Println("Open http://192.168.119.118:9999 in your browser")
	err := http.ListenAndServe(":"+port, nil)
	if err != nil {
		log.Fatal("ListenAndServe: ", err)
	}
}
