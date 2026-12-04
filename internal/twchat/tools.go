// Package twchat exposes a small set of Teamwork Chat API endpoints as MCP
// tools. The Chat API is served at /chat/v7/... on the same installation host
// as the Projects API and authenticates with the same bearer token, so these
// tools reuse the shared twapi.Engine instead of a dedicated SDK.
package twchat

import (
	"github.com/teamwork/mcp/v2/pkg/toolsets"
	twapi "github.com/teamwork/twapi-go-sdk"
)

const chatDescription = "Read conversations, messages, and people, and send or edit messages in Teamwork Chat."

// Sub-toolset key for twchat. This is the valid value for the -toolsets flag
// when selecting Teamwork Chat functionality.
const (
	// ToolsetChat covers reading conversations/messages/people and sending or
	// editing messages.
	ToolsetChat toolsets.Method = "twchat-chat"
)

// Tool method names as exposed to MCP clients.
const (
	// MethodCurrentUserGet retrieves the current authenticated chat user.
	MethodCurrentUserGet toolsets.Method = "twchat-get_current_user"
	// MethodConversationList lists conversations for the current user.
	MethodConversationList toolsets.Method = "twchat-list_conversations"
	// MethodConversationGet retrieves a single conversation.
	MethodConversationGet toolsets.Method = "twchat-get_conversation"
	// MethodMessageList lists messages within a conversation.
	MethodMessageList toolsets.Method = "twchat-list_messages"
	// MethodPeopleList lists people in the installation.
	MethodPeopleList toolsets.Method = "twchat-list_people"
	// MethodMessageSend posts a message to a conversation.
	MethodMessageSend toolsets.Method = "twchat-send_message"
	// MethodMessageUpdate replaces the body of an existing message.
	MethodMessageUpdate toolsets.Method = "twchat-update_message"
	// MethodDMGetOrCreate resolves (or creates) the 1:1 conversation with a person.
	MethodDMGetOrCreate toolsets.Method = "twchat-get_or_create_dm"
	// MethodSendDM sends a direct message to a person.
	MethodSendDM toolsets.Method = "twchat-send_dm"
)

func init() {
	toolsets.RegisterMethod(ToolsetChat)
}

// DefaultToolsetGroup creates a default ToolsetGroup for Teamwork Chat. Write
// tools (send_message, update_message, send_dm, get_or_create_dm) are skipped automatically when
// readOnly is true. get_or_create_dm is a write tool because it creates the 1:1
// conversation when one does not already exist.
func DefaultToolsetGroup(readOnly bool, engine *twapi.Engine) *toolsets.ToolsetGroup {
	group := toolsets.NewToolsetGroup(readOnly).SetNamespace("twchat", "chat")

	group.AddToolset(toolsets.NewToolset(ToolsetChat, chatDescription).
		AddWriteTools(
			MessageSend(engine),
			MessageUpdate(engine),
			SendDM(engine),
			DMGetOrCreate(engine),
		).
		AddReadTools(
			CurrentUserGet(engine),
			ConversationList(engine),
			ConversationGet(engine),
			MessageList(engine),
			PeopleList(engine),
		))

	return group
}
