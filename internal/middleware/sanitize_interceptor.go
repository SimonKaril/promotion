package middleware

import (
	"context"
	"strings"

	"google.golang.org/grpc"
	gproto "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"git.168tzi.com/cash/promotion/utils"
)

var sanitizableRPCMethods = map[string]struct{}{
	"CreateDepositPromotion":      {},
	"CreateFirstDepositPromotion": {},
	"CreateRegisterPromotion":     {},
	"CreateInvitationPromotion":   {},
	"CreateLuckyWheelPromotion":   {},
	"CreateSignInPromotion":       {},
	"CreateExternalPromotion":     {},
	"UpdateDepositPromotion":      {},
	"UpdateFirstDepositPromotion": {},
	"UpdateRegisterPromotion":     {},
	"UpdateInvitationPromotion":   {},
	"UpdateLuckyWheelPromotion":   {},
	"UpdateSignInPromotion":       {},
	"UpdateExternalPromotion":     {},
}

// NewSanitizeUnaryInterceptor returns a grpc.UnaryServerInterceptor that
// sanitizes incoming protobuf messages using utils.SanitizeProto before
// passing them to the handler.
func NewSanitizeUnaryInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		// Only run sanitization for Create/Update RPCs that include LocalizedContent
		if pm, ok := req.(gproto.Message); ok {
			method := info.FullMethod
			// Extract method name from full method (format: /package.Service/Method)
			parts := strings.Split(method, "/")
			if len(parts) >= 3 {
				methodName := parts[len(parts)-1]
				if _, exists := sanitizableRPCMethods[methodName]; exists && containsLocalizedContent(pm) {
					utils.SanitizeProto(pm)
				}
			}
		}
		return handler(ctx, req)
	}
}

// containsLocalizedContent returns true when the message descriptor (recursively)
// contains a field whose message type is promotion.LocalizedContent.
func containsLocalizedContent(pm gproto.Message) bool {
	if pm == nil {
		return false
	}
	md := pm.ProtoReflect().Descriptor()
	return messageDescriptorHasLocalized(md)
}

func messageDescriptorHasLocalized(md protoreflect.MessageDescriptor) bool {
	if md == nil {
		return false
	}
	if string(md.FullName()) == "promotion.LocalizedContent" {
		return true
	}
	fields := md.Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		// map value
		if fd.IsMap() {
			mv := fd.MapValue()
			if mv != nil && mv.Message() != nil {
				if string(mv.Message().FullName()) == "promotion.LocalizedContent" {
					return true
				}
				if messageDescriptorHasLocalized(mv.Message()) {
					return true
				}
			}
			continue
		}
		// repeated/message field
		if fd.Kind() == protoreflect.MessageKind {
			if fd.Message() != nil {
				if string(fd.Message().FullName()) == "promotion.LocalizedContent" {
					return true
				}
				if messageDescriptorHasLocalized(fd.Message()) {
					return true
				}
			}
		}
	}
	return false
}
