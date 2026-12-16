package messagespostgres

func mentionIDsSQL(chatExpr, namesExpr string) string {
	return `ARRAY(
		SELECT u.id
		FROM users AS u
		JOIN chat_members AS member ON member.user_id = u.id
		WHERE member.chat_id = ` + chatExpr + `::uuid
		  AND u.username = ANY(` + namesExpr + `::text[])
		ORDER BY u.id
	)`
}
