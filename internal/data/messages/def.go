package messages

type Message string

const (
	// Resource-related Messages.
	SuccessListRes          Message = "resources listed successfully"
	SuccessGetRes           Message = "resource %s of kind %s fetched successfully"
	SuccessCreateRes        Message = "resource %s of kind %s created successfully"
	SuccessUpdateRes        Message = "resource %s of kind %s updated successfully"
	SuccessPatchRes         Message = "resource %s of kind %s patched successfully"
	SuccessDeleteRes        Message = "resource %s of kind %s deleted successfully"
	SuccessRecordResCreated Message = "resource created successfully"
	SuccessRecordResUpdated Message = "resource updated successfully"

	// Status Messages.
	SuccessOperation Message = "operation completed successfully"
	SuccessCreation  Message = "creation completed successfully"
	SuccessDeletion  Message = "deletion completed successfully"
	SuccessUpdate    Message = "update completed successfully"

	// Server-related Messages.
	SuccessReceivedShutdownSig      Message = "received shutdown signal, cleaning up..."
	SuccessContextCanceled          Message = "context canceled, cleaning up..."
	SuccessStartingServer           Message = "starting server on port"
	SuccessServiceHealthCheckPassed Message = "service health check passed"
	SuccessServiceRestarting        Message = "restarting service due to health check failure..."

	// Authorization-related Messages.
	SuccessAuthzEnabled Message = "authz middleware enabled"
)
