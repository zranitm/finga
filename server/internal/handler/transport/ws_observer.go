package transport

import "time"

// WSObserver counts the conversation's traffic.
type WSObserver interface {
	// Command hears each command's type, the code it ended with and its time.
	Command(command, code string, took time.Duration)
	MessageIn(msgType string)
	MessageOut(msgType string)
	// WelcomeSent hears each Welcome's encoded size, kind login or rejoin.
	WelcomeSent(kind string, bytes int)
	SlowConsumer()
}
