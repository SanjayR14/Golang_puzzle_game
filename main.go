package main
import (
	"fmt"
	"io"
	"log"
	"net/http"
	_ "strconv"
	"sync"

	"gopuzzle/puzzle"

	"github.com/gin-gonic/gin"
)

const DEFAULT_GRID_SIZE = 3
const MAX_STAGES = 5

var originalImages = make(map[string][]byte)
var imageMutex sync.RWMutex

func main() {
	fmt.Println("Starting GoPuzzle server (Multi-Stage version)...")
	gin.SetMode(gin.DebugMode)
	router := gin.Default()
	router.Use(CORSMiddleware())
	router.Static("/static", "./static")
	router.GET("/", func(c *gin.Context) {
		if _, err := c.Request.URL.Query()["noCache"]; err {
			c.Header("Cache-Control", "no-cache")
		}
		c.File("./static/index.html")
	})
	router.POST("/api/upload", handleUploadAndStage)

	port := "9080"
	fmt.Printf("Server listening on http://localhost:%s\n", port)
	log.Fatal(router.Run(":" + port))
}
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*") 
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Origin, Content-Type, Accept")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}
func handleUploadAndStage(c *gin.Context) {
	log.Println("------------ New Request to /api/upload ------------")
	reqPuzzleID := c.PostForm("puzzleId")
	reqOperation := c.PostForm("operation")
	log.Printf("Received form value puzzleId: '%s'", reqPuzzleID)
	log.Printf("Received form value operation: '%s'", reqOperation)
	var originalImageData []byte
	var err error
	isNewUpload := false
	if reqPuzzleID == "" || reqOperation == "" {
		isNewUpload = true
		log.Println("Condition (reqPuzzleID == \"\" || reqOperation == \"\") is TRUE. Handling as initial upload.")
		file, header, errForm := c.Request.FormFile("imageFile")                                                    
		if errForm != nil {
			log.Printf("Error getting form file: %v", errForm)
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Could not get image file from request: %v", errForm)})
			return
		}
		defer file.Close()
		log.Printf("Uploaded File: %+v\n", header.Filename)

		originalImageData, err = io.ReadAll(file)
		if err != nil {
			log.Printf("Error reading file bytes: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not read image file"})
			return
		}
		if reqOperation == "" {
			reqOperation = "normal"
		}

	} else {
		log.Println("Condition (reqPuzzleID == \"\" || reqOperation == \"\") is FALSE. Handling as next stage request.")
		log.Printf("Attempting to retrieve data for PuzzleID: %s, Operation: %s", reqPuzzleID, reqOperation)
		imageMutex.RLock()
		var found bool
		originalImageData, found = originalImages[reqPuzzleID]
		imageMutex.RUnlock()

		if !found {
			log.Printf("Error: Original image data not found for PuzzleID: %s", reqPuzzleID)
			c.JSON(http.StatusNotFound, gin.H{"error": "Original puzzle data not found. Please start over."})
			return
		}
		log.Printf("Retrieved original image data for %s (length %d)", reqPuzzleID, len(originalImageData))
	}
	gridSize := DEFAULT_GRID_SIZE
	puzzleState, err := puzzle.CreatePuzzle(originalImageData, gridSize, reqOperation)
	if err != nil {
		log.Printf("Error creating puzzle (op: %s): %v", reqOperation, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("Could not create puzzle: %v", err)})
		return
	}
	if isNewUpload {
		storeID := puzzleState.PuzzleID
		imageMutex.Lock()
		originalImages[storeID] = originalImageData
		imageMutex.Unlock()
		log.Printf("Stored original image data for new PuzzleID: %s", storeID)
	}

	log.Printf("Puzzle created/updated successfully: ID %s, %d pieces", puzzleState.PuzzleID, len(puzzleState.Pieces))
	c.JSON(http.StatusOK, puzzleState)
}
