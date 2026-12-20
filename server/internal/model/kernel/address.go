package kernel

// Address is where a push goes: one character, one connection, every connection of an account, or those of one login session. A module's Push port takes one beside the event, and the push package finds the connections it names.
type Address struct {
	kind      addressKind
	character CharacterID
	conn      string
	account   AccountID
	session   SessionID
}

type addressKind uint8

const (
	toCharacter addressKind = iota + 1
	toConnection
	toAccount
	toSession
)

// ToCharacter is the connection that plays the character.
func ToCharacter(id CharacterID) Address { return Address{kind: toCharacter, character: id} }

// ToConnection is the connection named conn.
func ToConnection(conn string) Address { return Address{kind: toConnection, conn: conn} }

// ToAccount is the connection of the account's current login.
func ToAccount(id AccountID) Address { return Address{kind: toAccount, account: id} }

// ToSession is the connection of one login session.
func ToSession(id SessionID) Address { return Address{kind: toSession, session: id} }

// Character is the character the address names, if it names one.
func (a Address) Character() (CharacterID, bool) { return a.character, a.kind == toCharacter }

// Connection is the connection the address names, if it names one.
func (a Address) Connection() (string, bool) { return a.conn, a.kind == toConnection }

// Account is the account the address names, if it names one.
func (a Address) Account() (AccountID, bool) { return a.account, a.kind == toAccount }

// Session is the login session the address names, if it names one.
func (a Address) Session() (SessionID, bool) { return a.session, a.kind == toSession }
