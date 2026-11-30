package basic

import "time"

// 消息类型常量
const (
	MessageTypeText  = "text"  // 文本消息
	MessageTypeImage = "image" // 图片消息
)

type IMMessage struct {
	ID              uint      `gorm:"primarykey;autoIncrement;index:idx_msg_conv,priority:2;index:idx_msg_conv_sender,priority:3;index:idx_msg_sender,priority:2;index:idx_msg_receiver,priority:2;comment:主键ID"`
	CreatedAt       time.Time `gorm:"column:created_at;comment:创建时间"`
	ConversationID  uint      `gorm:"not null;index:idx_msg_conv,priority:1;index:idx_msg_conv_sender,priority:1;comment:会话ID"`
	SenderID        uint      `gorm:"not null;index:idx_msg_conv_sender,priority:2;index:idx_msg_sender,priority:1;uniqueIndex:uk_msg_client,priority:1;comment:发送者ID"`
	ReceiverID      uint      `gorm:"not null;index:idx_msg_receiver,priority:1;comment:接收者ID"`
	MsgType         string    `gorm:"size:20;not null;default:text;comment:消息类型(text/image)"`
	Content         string    `gorm:"type:text;not null;comment:消息内容"`
	ClientMsgID     string    `gorm:"size:64;not null;uniqueIndex:uk_msg_client,priority:2;comment:客户端幂等ID"`
	ReplyToID       uint      `gorm:"not null;default:0;comment:被引用消息ID，0 表示无引用"`
	ReplyToSenderID uint      `gorm:"not null;default:0;comment:被引用消息发送者ID快照"`
	ReplyToMsgType  string    `gorm:"size:20;not null;default:'';comment:被引用消息类型快照"`
	ReplyToContent  string    `gorm:"type:text;comment:被引用消息内容快照"`
	ReplyRecalled   bool      `gorm:"not null;default:false;comment:被引用消息是否已撤回"`
	Recalled        bool      `gorm:"not null;default:false;comment:是否已撤回"`
}

func NewIMMessage(conversationID, senderID, receiverID uint, msgType, content, clientMsgID string) *IMMessage {
	return &IMMessage{
		ConversationID: conversationID,
		SenderID:       senderID,
		ReceiverID:     receiverID,
		MsgType:        msgType,
		Content:        content,
		ClientMsgID:    clientMsgID,
	}
}

func (IMMessage) TableName() string {
	return "im_messages"
}
