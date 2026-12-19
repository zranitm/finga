package transport

import "time"

// CommandObserver hears each command's type, the code it ended with and its time.
type CommandObserver interface {
	Command(command, code string, took time.Duration)
}

// Observer counts the conversation's traffic.
type Observer interface {
	CommandObserver
	MessageIn(msgType string)
	MessageOut(msgType string)
	// WelcomeSent hears each Welcome's encoded size, kind login or rejoin.
	WelcomeSent(kind string, bytes int)
	SlowConsumer()
}
