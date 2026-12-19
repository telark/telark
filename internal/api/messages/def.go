package messages

type Message string

const (
	// Resource-related Messages.
	SuccessListRes          Message = "resources listed successfully"
	SuccessGetRes           Message = "resource %s of kind %s fetched successfully"
	SuccessCreateRes        Message = "resource %s of kind %s created successfully"
	SuccessUpdateRes        Message = "resource %s of kind %s updated successfully"
	SuccessDeleteRes        Message = "resource %s of kind %s deleted successfully"
	SuccessRecordResCreated Message = "resource created successfully"

	// Status Messages.
	SuccessOperation Message = "operation completed successfully"
	SuccessUpdate    Message = "update completed successfully"

	// Server-related Messages.
	SuccessStartingServer Message = "starting server on port"
)
