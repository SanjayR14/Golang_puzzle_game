console.log("GoPuzzle Swap Grid script loaded.");
const imageUpload = document.getElementById('imageUpload');
const startButton = document.getElementById('startButton');
const puzzleGrid = document.getElementById('puzzleGrid');
const timerDisplay = document.getElementById('timer');
const messageArea = document.getElementById('messageArea');
const bodyElement = document.body;
let currentPuzzleId = null; 
let currentStageId = null; 
let piecesData = [];
let gridSize = 3;
let timerInterval = null;
let secondsElapsed = 0;
const TIME_LIMIT = 60; 
let gameActive = false;
let currentStage = 0; 
const stageOperations = [
    "normal",       
    "grayscale",   
    "flip",        
    "mirror",      
    "rotate90",     
    "boxblur",     
    "gaussian",   
    "sobel",        
];
const MAX_STAGES = stageOperations.length; 
let draggedCell = null;
const messageInput = document.getElementById('messageInput');
const chatbox = document.getElementById('chatbox');
const sendButton = document.getElementById('sendButton');
const statusDiv = document.getElementById('status');
const wsProtocol = window.location.protocol === 'https:' ? 'wss://' : 'ws://';
const wsUrl = 'ws://192.168.119.118:9999/ws';
let ws;
function connectWebSocket() {
    statusDiv.textContent = `Connecting to ${wsUrl}...`;
    ws = new WebSocket(wsUrl);
    ws.onopen = function(event) {
        console.log("WebSocket connection opened");
        statusDiv.textContent = 'Connected!';
        messageInput.disabled = false;
        sendButton.disabled = false;
        addSystemMessage("Connected to chat server.");
    };
    ws.onmessage = function(event) {
        console.log("Message from server: ", event.data);
        addChatMessage(event.data);
    };
    ws.onclose = function(event) {
        console.log("WebSocket connection closed", event);
        statusDiv.textContent = 'Disconnected. Attempting to reconnect...';
        messageInput.disabled = true;
        sendButton.disabled = true;
        addSystemMessage("Disconnected. Trying to reconnect...");
        setTimeout(connectWebSocket, 5000);
    };
    ws.onerror = function(event) {
        console.error("WebSocket error observed:", event);
        statusDiv.textContent = 'Connection Error!';
        addSystemMessage("Connection error.");
    };
}
function sendMessage() {
    const message = messageInput.value.trim();
    if (message && ws && ws.readyState === WebSocket.OPEN) {
        ws.send(message); 
        messageInput.value = '';
    } else if (!ws || ws.readyState !== WebSocket.OPEN) {
         addSystemMessage("Cannot send message: Not connected.");
    }
}
sendButton.addEventListener('click', sendMessage);
messageInput.addEventListener('keypress', function(event) {
    if (event.key === 'Enter') {
        sendMessage();
    }
});
function addChatMessage(message) {
    const msgElement = document.createElement('p');
    msgElement.textContent = message; 
    chatbox.appendChild(msgElement);
    chatbox.scrollTop = chatbox.scrollHeight;
}
 function addSystemMessage(message) {
    const msgElement = document.createElement('p');
    msgElement.style.fontStyle = 'italic';
    msgElement.style.color = 'gray';
    msgElement.textContent = message;
    chatbox.appendChild(msgElement);
    chatbox.scrollTop = chatbox.scrollHeight;
}
messageInput.disabled = true;
sendButton.disabled = true;
connectWebSocket();
startButton.addEventListener('click', handleStartFirstGame);
imageUpload.addEventListener('change', handleImageSelect);
function handleImageSelect(event) {
    const file = event.target.files[0];
    messageArea.textContent = file ? `Selected: ${file.name}. Click Start.` : "";
    currentStage = 0;
    currentPuzzleId = null;
     resetGame();
     messageArea.textContent = file ? `Selected: ${file.name}. Click Start.` : "Select an image.";
}
async function handleStartFirstGame() {
     if (!imageUpload.files || imageUpload.files.length === 0) {
        messageArea.textContent = "Please select an image first!";
        return;
    }
     resetGame();
     currentStage = 1;
     await requestStage(currentStage);
}

async function requestStage(stageNum) {
    if (stageNum <= 0 || stageNum > stageOperations.length) {
        console.error(`Invalid stage number requested: ${stageNum}`);
        messageArea.textContent = `Error: Invalid stage requested.`;
        return;
    }

    const operation = stageOperations[stageNum - 1];
    messageArea.textContent = `Loading Stage ${stageNum} (${operation})...`;
    setGameActive(false);

    const fetchURL = '/api/upload';
    let fetchOptions = { method: 'POST' };
    let logParams = {};

    if (stageNum === 1) {
        console.log("Requesting Stage 1 (Initial Upload)");
        const file = imageUpload.files[0];
        if (!file) {
            messageArea.textContent = "Error: No file selected for initial stage.";
            return;
        }
        const formData = new FormData();
        formData.append('imageFile', file);
        fetchOptions.body = formData;
        logParams = { file: file.name };
    } else {
        console.log(`Requesting Stage ${stageNum} for Original Puzzle ID: ${currentPuzzleId}`);

        if (!currentPuzzleId) {
            messageArea.textContent = "Error: Original puzzle ID missing. Cannot request next stage.";
            console.error("Attempted to request next stage, but currentPuzzleId is missing!");
            setGameActive(false);
            return;
        }

        const bodyParams = new URLSearchParams();
        bodyParams.append('puzzleId', currentPuzzleId);
        bodyParams.append('operation', operation);

        logParams = { puzzleId: currentPuzzleId, operation: operation };
        console.log(`Sending body params: puzzleId=${currentPuzzleId}, operation=${operation}`);

        fetchOptions.body = bodyParams;
        fetchOptions.headers = { 'Content-Type': 'application/x-www-form-urlencoded' };
    }

    try {
        console.log(`Fetching ${fetchURL} with params:`, logParams);
        const response = await fetch(fetchURL, fetchOptions);
        if (!response.ok) {
             let errorMsgFromServer = `Status: ${response.statusText}`;
            try {
                 const errorData = await response.json();
                 errorMsgFromServer = errorData.error || errorMsgFromServer;
            } catch (e) { /* Response might not be JSON */ }
            throw new Error(`HTTP error! status: ${response.status} - ${errorMsgFromServer}`);
        }

        const data = await response.json();
        console.log(`Received puzzle data for Stage ${stageNum}:`, data);
        if (!data.puzzleId || !data.pieces || data.pieces.length === 0 || !data.origWidth || !data.origHeight) {
            throw new Error("Invalid or incomplete puzzle data received for stage.");
        }

        if (stageNum === 1) {
            currentPuzzleId = data.puzzleId;
            console.log(`Stored initial currentPuzzleId: ${currentPuzzleId}`);
        }
        currentStageId = data.puzzleId;
        piecesData = data.pieces;
        gridSize = Math.round(Math.sqrt(piecesData.length));
        if (gridSize * gridSize !== piecesData.length) {
            console.warn("Non-square grid received.");
        }

        setupGrid(data.origWidth, data.origHeight);
        renderShuffledPieces();
        startTimer();
        setGameActive(true);
        messageArea.textContent = `Stage ${stageNum}/${stageOperations.length} (${operation}) started! ${TIME_LIMIT} seconds.`;

    } catch (error) {
        console.error(`Error loading stage ${stageNum}:`, error);
        messageArea.textContent = `Error loading stage ${stageNum}: ${error.message}`;
        setGameActive(false);
        puzzleGrid.innerHTML = `<p>(Error loading stage ${stageNum})</p>`;
    }
}
function setupGrid(imageWidth, imageHeight) {
    puzzleGrid.innerHTML = ''; 
    puzzleGrid.style.width = `${imageWidth}px`;
    puzzleGrid.style.height = `${imageHeight}px`;
    puzzleGrid.style.gridTemplateColumns = `repeat(${gridSize}, 1fr)`;
    puzzleGrid.style.gridTemplateRows = `repeat(${gridSize}, 1fr)`;

    const expectedPieceCount = gridSize * gridSize;
    for (let i = 0; i < expectedPieceCount; i++) {
         if (i >= piecesData.length) {
             console.warn(`Attempting to create cell ${i}, but only ${piecesData.length} pieces received.`);
             break;
         }
        const cell = document.createElement('div');
        cell.classList.add('grid-cell');
        cell.id = `cell-${i}`; 
        cell.draggable = true; 
        cell.dataset.correctIndex = i;
        addCellDragHandlers(cell);
        puzzleGrid.appendChild(cell);
    }
    console.log(`Setup ${gridSize}x${gridSize} grid for stage ${currentStage}`);
}

function renderShuffledPieces() {
    const originalIndexes = piecesData.map((_, index) => index);
    const shuffledIndexes = shuffleArray(originalIndexes);
    console.log("Shuffled Piece Order (indexes):", shuffledIndexes);

    const cells = puzzleGrid.querySelectorAll('.grid-cell');
    cells.forEach((cell, cellIndex) => {
        if (cellIndex >= shuffledIndexes.length) {
             console.error(`Cell index ${cellIndex} out of bounds for shuffled indexes.`);
             cell.style.backgroundImage = 'none';
             cell.dataset.currentPieceIndex = '-1';
             return;
        }
        const pieceDataIndex = shuffledIndexes[cellIndex];
        if (pieceDataIndex < 0 || pieceDataIndex >= piecesData.length) {
             console.error(`Invalid piece data index ${pieceDataIndex} determined by shuffle for cell ${cellIndex}`);
             cell.style.backgroundImage = 'none';
             cell.dataset.currentPieceIndex = '-1';
             return;
        }

        const piece = piecesData[pieceDataIndex];
        if (!piece || !piece.imgSrc) {
            console.error(`Missing piece data or imgSrc for piece index ${pieceDataIndex} at cell ${cellIndex}`);
            cell.style.backgroundImage = 'none';
            cell.dataset.currentPieceIndex = '-1';
            return;
        }

        const cacheBuster = `?v=${new Date().getTime()}`;
        cell.style.backgroundImage = `url(${piece.imgSrc + cacheBuster})`;
        cell.dataset.currentPieceIndex = pieceDataIndex;
        updateCorrectness(cell);
    });
     if (gameActive) { checkForCompletion(false); }
}
function shuffleArray(array) {
    let currentIndex = array.length, randomIndex;
    while (currentIndex > 0) {
        randomIndex = Math.floor(Math.random() * currentIndex);
        currentIndex--;
        [array[currentIndex], array[randomIndex]] = [
            array[randomIndex], array[currentIndex]];
    }
    return array;
}
function addCellDragHandlers(cell) {
    cell.addEventListener('dragstart', handleDragStart);
    cell.addEventListener('dragend', handleDragEnd);
    cell.addEventListener('dragover', handleDragOver);
    cell.addEventListener('dragleave', handleDragLeave);
    cell.addEventListener('drop', handleDrop);
}

function handleDragStart(e) {
    if (!gameActive) { e.preventDefault(); return; }
    draggedCell = e.target;
    e.dataTransfer.effectAllowed = 'move';
    setTimeout(() => {
        if(draggedCell) draggedCell.classList.add('dragging');
    }, 0);
}

function handleDragEnd(e) {
    if (draggedCell) {
        draggedCell.classList.remove('dragging');
    }
    puzzleGrid.querySelectorAll('.grid-cell').forEach(c => c.classList.remove('drag-over'));
    draggedCell = null;
}

function handleDragOver(e) {
    e.preventDefault();
    if (!draggedCell || !gameActive || e.target === draggedCell) return;

    if (e.target.classList.contains('grid-cell')) {
        e.dataTransfer.dropEffect = 'move';
        e.target.classList.add('drag-over');
        puzzleGrid.querySelectorAll('.grid-cell.drag-over').forEach(c => {
            if (c !== e.target) c.classList.remove('drag-over');
        });
    } else {
         e.dataTransfer.dropEffect = 'none';
    }
}

function handleDragLeave(e) {
    if (e.target.classList.contains('grid-cell')) {
        e.target.classList.remove('drag-over');
    }
}

function handleDrop(e) {
    e.preventDefault();
    if (!draggedCell || !gameActive) return;

    const dropTargetCell = e.currentTarget;
    dropTargetCell.classList.remove('drag-over'); 
    if (dropTargetCell === draggedCell) {
        console.log("Dropped on self, no swap.");
        return;
    }

    console.log(`Swapping ${draggedCell.id} with ${dropTargetCell.id}`);
    const sourceBg = draggedCell.style.backgroundImage;
    draggedCell.style.backgroundImage = dropTargetCell.style.backgroundImage;
    dropTargetCell.style.backgroundImage = sourceBg;
    const sourcePieceIndex = draggedCell.dataset.currentPieceIndex;
    draggedCell.dataset.currentPieceIndex = dropTargetCell.dataset.currentPieceIndex;
    dropTargetCell.dataset.currentPieceIndex = sourcePieceIndex;
    updateCorrectness(draggedCell);
    updateCorrectness(dropTargetCell);
    if (gameActive) { checkForCompletion(true); }
}
function updateCorrectness(cell) {
    const currentIdx = parseInt(cell.dataset.currentPieceIndex, 10);
    const correctIdx = parseInt(cell.dataset.correctIndex, 10);
    if (!isNaN(currentIdx) && !isNaN(correctIdx) && currentIdx === correctIdx) {
        cell.classList.add('correct');
    } else {
        cell.classList.remove('correct');
    }
}

function startTimer() {
    stopTimer();
    secondsElapsed = 0;
    timerDisplay.textContent = `Time: ${secondsElapsed}s / ${TIME_LIMIT}s`;
    timerInterval = setInterval(() => {
        if (!gameActive) {
            stopTimer();
            return;
        }
        secondsElapsed++;
        timerDisplay.textContent = `Time: ${secondsElapsed}s / ${TIME_LIMIT}s`;
        if (secondsElapsed >= TIME_LIMIT) {
            handleTimeUp();
        }
    }, 1000);
}

function stopTimer() {
    clearInterval(timerInterval);
    timerInterval = null;
}

function handleTimeUp() {
    stopTimer();
    setGameActive(false);
    messageArea.textContent = `Time's Up for Stage ${currentStage}! Try starting a new game.`;
    disableGameInteraction(); 
}

function resetGame() {
    stopTimer();
    setGameActive(false);
    secondsElapsed = 0;
    currentStage = 0;
    currentPuzzleId = null;
    currentStageId = null;
    timerDisplay.textContent = "Time: 0s";
    puzzleGrid.innerHTML = '<p>Puzzle will appear here.</p>'; 
    puzzleGrid.style.width = 'auto';
    puzzleGrid.style.height = 'auto';
    puzzleGrid.classList.remove('solved'); 
    messageArea.textContent = "Select an image and click Start.";
    piecesData = []; 
    draggedCell = null;
    enableGameInteraction(); 
}
function checkForCompletion(allowStageAdvance = false) {
    if (!piecesData || piecesData.length === 0 || !gameActive) return;

    const cells = puzzleGrid.querySelectorAll('.grid-cell');
    if (cells.length !== piecesData.length) {
        console.warn("Mismatch between cell count and piece data count during completion check.");
        return;
    }

    let allCorrect = true;
    for (let cell of cells) {
        const currentIdx = parseInt(cell.dataset.currentPieceIndex, 10);
        const correctIdx = parseInt(cell.dataset.correctIndex, 10);
        if (isNaN(currentIdx) || isNaN(correctIdx) || currentIdx !== correctIdx) {
            allCorrect = false;
            break;
        }
    }
    if (allCorrect) {
        stopTimer();
        setGameActive(false); 
        disableGameInteraction(); 
        puzzleGrid.classList.add('solved');
        if (allowStageAdvance) {
            if (currentStage < stageOperations.length) {
                messageArea.textContent = `Stage ${currentStage} Solved! Loading next stage...`;
                console.log(`STAGE ${currentStage} SOLVED! Advancing.`);
                currentStage++;
                setTimeout(() => {
                    puzzleGrid.classList.remove('solved');
                    requestStage(currentStage);
                }, 1500);
            } else {
                messageArea.textContent = `All ${stageOperations.length} Stages Solved! Congratulations!`;
                console.log("ALL STAGES SOLVED!");
            }
        } else {
             console.log("Initial render check complete, puzzle is already solved.");
             messageArea.textContent = `Puzzle Solved Immediately!`;
        }
    } else {
         if (gameActive) {
             const timeLeft = TIME_LIMIT - secondsElapsed;
             const operation = (currentStage > 0 && currentStage <= stageOperations.length) ? stageOperations[currentStage - 1] : "unknown";
             messageArea.textContent = `Stage ${currentStage}/${stageOperations.length} (${operation}): ${timeLeft > 0 ? timeLeft : 0} seconds left.`;
         }
    }
}
function setGameActive(isActive) {
    gameActive = isActive;
    bodyElement.dataset.gameActive = String(isActive);
    if (isActive) {
        enableGameInteraction();
    } else {
        disableGameInteraction();
    }
}
function disableGameInteraction() {
    puzzleGrid.querySelectorAll('.grid-cell').forEach(cell => {
        cell.draggable = false;
    });
    console.log("Game interaction DISABLED.");
}
function enableGameInteraction() {
    puzzleGrid.querySelectorAll('.grid-cell').forEach(cell => {
        cell.draggable = true;
    });
    console.log("Game interaction ENABLED.");
    puzzleGrid.classList.remove('solved');
}