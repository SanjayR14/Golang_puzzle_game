package puzzle

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	// "strconv" // Unused import

	"github.com/disintegration/imaging"
	"github.com/google/uuid"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

type PieceInfo struct {
	ID          string `json:"id"`
	ImgSrc      string `json:"imgSrc"`
	OrigX       int    `json:"origX"`
	OrigY       int    `json:"origY"`
	PieceWidth  int    `json:"pieceWidth"`
	PieceHeight int    `json:"pieceHeight"`
}

type PuzzleState struct {
	PuzzleID    string      `json:"puzzleId"`
	Pieces      []PieceInfo `json:"pieces"`
	Dimensions  string      `json:"dimensions"`
	OrigWidth   int         `json:"origWidth"`
	OrigHeight  int         `json:"origHeight"`
	PieceWidth  int         `json:"pieceWidth"`
	PieceHeight int         `json:"pieceHeight"`
	Operation   string      `json:"operation"`
}

const TEMP_PIECE_DIR = "static/temp_pieces"

func CreatePuzzle(originalImgData []byte, gridSize int, operationType string) (*PuzzleState, error) {
	log.Printf("CreatePuzzle called with grid size %d, operation '%s'", gridSize, operationType)

	img, format, err := image.Decode(bytes.NewReader(originalImgData))
	if err != nil {
		return nil, fmt.Errorf("failed to decode original image: %w", err)
	}
	log.Printf("Decoded original image format: %s", format)

	processedImg := applyOperation(img, operationType)
	if processedImg == nil {
		return nil, fmt.Errorf("failed to apply operation '%s' (result was nil)", operationType)
	}

	bounds := processedImg.Bounds()
	imgWidth := bounds.Dx()
	imgHeight := bounds.Dy()
	log.Printf("Processed image dimensions: %d x %d", imgWidth, imgHeight)

	if gridSize <= 0 {
		return nil, fmt.Errorf("grid size must be positive, got %d", gridSize)
	}

	pieceWidth := imgWidth / gridSize
	pieceHeight := imgHeight / gridSize

	if pieceWidth == 0 || pieceHeight == 0 {
		log.Printf("Warning: Calculated piece width (%d) or height (%d) is zero. Grid size (%d) might be too large for image dimensions (%dx%d).", pieceWidth, pieceHeight, gridSize, imgWidth, imgHeight)
	}

	puzzleID := uuid.New().String()
	puzzlePieceDir := filepath.Join(TEMP_PIECE_DIR, puzzleID)
	err = os.MkdirAll(puzzlePieceDir, 0755)
	if err != nil {
		return nil, fmt.Errorf("failed to create piece directory '%s': %w", puzzlePieceDir, err)
	}
	log.Printf("Created directory for puzzle pieces: %s", puzzlePieceDir)

	generatedPieces := []PieceInfo{}
	subImager, canSubImage := processedImg.(interface {
		SubImage(r image.Rectangle) image.Image
	})
	if !canSubImage {
		log.Println("Processed image type does not support SubImage interface, using manual copy (potentially slower).")
	}

	for y := 0; y < gridSize; y++ {
		for x := 0; x < gridSize; x++ {
			minX := x * pieceWidth
			minY := y * pieceHeight
			maxX := minX + pieceWidth
			maxY := minY + pieceHeight

			if x == gridSize-1 {
				maxX = imgWidth
			}
			if y == gridSize-1 {
				maxY = imgHeight
			}

			if maxX > imgWidth { maxX = imgWidth }
			if maxY > imgHeight { maxY = imgHeight }

			rect := image.Rect(minX, minY, maxX, maxY)
			currentPieceWidth := rect.Dx()
			currentPieceHeight := rect.Dy()

			if currentPieceWidth <= 0 || currentPieceHeight <= 0 {
                log.Printf("Skipping piece (%d, %d) due to zero or negative size (%dx%d) at rect %v", x, y, currentPieceWidth, currentPieceHeight, rect)
				continue
			}

			var pieceImage image.Image
			if canSubImage {
				pieceImage = subImager.SubImage(rect)
			} else {
				pieceNRGBA := image.NewNRGBA(image.Rect(0, 0, currentPieceWidth, currentPieceHeight))
				draw.Draw(pieceNRGBA, pieceNRGBA.Bounds(), processedImg, image.Pt(minX, minY), draw.Src)
				pieceImage = pieceNRGBA
			}

			pieceFilename := fmt.Sprintf("piece_%d_%d.png", x, y)
			pieceFilepath := filepath.Join(puzzlePieceDir, pieceFilename)

			outFile, err := os.Create(pieceFilepath)
			if err != nil {
				log.Printf("Error creating piece file %s: %v. Skipping piece (%d, %d).", pieceFilepath, err, x, y)
				continue
			}

			encodeErr := png.Encode(outFile, pieceImage)
			closeErr := outFile.Close()

			if encodeErr != nil {
				log.Printf("Error encoding piece %s: %v. Skipping piece (%d, %d).", pieceFilename, encodeErr, x, y)
				continue
			}
			if closeErr != nil {
				log.Printf("Error closing piece file %s after successful encoding: %v", pieceFilename, closeErr)
			}

			imgSrc := "/" + filepath.ToSlash(pieceFilepath)
			info := PieceInfo{
				ID:          fmt.Sprintf("p_%d_%d", x, y),
				ImgSrc:      imgSrc,
				OrigX:       x,
				OrigY:       y,
				PieceWidth:  currentPieceWidth,
				PieceHeight: currentPieceHeight,
			}
			generatedPieces = append(generatedPieces, info)
		}
	}

	if len(generatedPieces) == 0 {
		log.Printf("Error: No valid puzzle pieces were generated for puzzle ID %s.", puzzleID)
		return nil, fmt.Errorf("failed to generate any valid puzzle pieces")
	}

	state := PuzzleState{
		PuzzleID:    puzzleID,
		Pieces:      generatedPieces,
		Dimensions:  fmt.Sprintf("%dx%d", gridSize, gridSize),
		OrigWidth:   imgWidth,
		OrigHeight:  imgHeight,
		PieceWidth:  pieceWidth,
		PieceHeight: pieceHeight,
		Operation:   operationType,
	}

	log.Printf("Successfully created puzzle %s with %d pieces.", puzzleID, len(generatedPieces))
	return &state, nil
}

func applyOperation(img image.Image, operationType string) image.Image {
	log.Printf("Applying operation: %s", operationType)
	switch operationType {
	case "normal":
		return img
	case "grayscale":
		return imaging.Grayscale(img)
	case "flip":
		return imaging.FlipV(img)
	case "mirror":
		return imaging.FlipH(img)
	case "rotate90":
		return imaging.Rotate90(img)
	case "rotate180":
		return imaging.Rotate180(img)
	case "rotate270":
		return imaging.Rotate270(img)
	case "rotate_angle":
		angle := 45.0
		log.Printf("Applying arbitrary angle rotation (%.1f degrees).", angle)
		return imaging.Rotate(img, angle, color.Transparent)
	case "rotate_shear":
		log.Println("Warning: 'rotate_shear' operation not implemented. Returning original image.")
		return img
	case "boxblur":
		sigma := 1.5
		log.Printf("Applying Box Blur (approximated with Gaussian Blur, sigma=%.2f)", sigma)
		return imaging.Blur(img, sigma)
	case "gaussian":
		sigma := 1.5
		log.Printf("Applying Gaussian Blur (sigma=%.2f)", sigma)
		return imaging.Blur(img, sigma)
	case "sobel":
		log.Printf("Applying Sobel Edge Detection")
		return SobelEdgeDetection(img)
	default:
		log.Printf("Warning: Unknown operation type '%s'. Returning original image.", operationType)
		return img
	}
}

func GrayscaleImage(img image.Image) *image.Gray {
	bounds := img.Bounds()
	grayImg := image.NewGray(bounds)
	draw.Draw(grayImg, bounds, img, bounds.Min, draw.Src)
	return grayImg
}

func SobelEdgeDetection(img image.Image) image.Image {
	bounds := img.Bounds()
	dst := image.NewGray(bounds)

	Gx := [3][3]int{
		{-1, 0, 1},
		{-2, 0, 2},
		{-1, 0, 1},
	}
	Gy := [3][3]int{
		{-1, -2, -1},
		{0, 0, 0},
		{1, 2, 1},
	}

	grayImg := GrayscaleImage(img)

	for y := bounds.Min.Y + 1; y < bounds.Max.Y-1; y++ {
		for x := bounds.Min.X + 1; x < bounds.Max.X-1; x++ {
			var gxSum, gySum int

			for ky := -1; ky <= 1; ky++ {
				for kx := -1; kx <= 1; kx++ {
					pixelValue := grayImg.GrayAt(x+kx, y+ky).Y
					weightGx := Gx[ky+1][kx+1]
					weightGy := Gy[ky+1][kx+1]
					gxSum += int(pixelValue) * weightGx
					gySum += int(pixelValue) * weightGy
				}
			}

			magnitudeFloat := math.Sqrt(float64(gxSum*gxSum + gySum*gySum))

			var magnitude uint8
			if magnitudeFloat > 255 {
				magnitude = 255
			} else if magnitudeFloat < 0 {
				magnitude = 0
			} else {
				magnitude = uint8(magnitudeFloat)
			}

			dst.SetGray(x, y, color.Gray{Y: magnitude})
		}
	}
	return dst
}