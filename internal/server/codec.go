package server

import (
	"encoding/json"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-kratos/kratos/v3/encoding"
	kerrors "github.com/go-kratos/kratos/v3/errors"
	"github.com/go-kratos/kratos/v3/transport"
	khttp "github.com/go-kratos/kratos/v3/transport/http"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

var (
	protoJSONMarshaler   = protojson.MarshalOptions{EmitUnpopulated: true}
	protoJSONUnmarshaler = protojson.UnmarshalOptions{DiscardUnknown: true}
)

// Kratos v3 registers standard library JSON for application/json. This service
// exposes protobuf messages over REST, so replace the "json" codec after the
// transport package initializes with a proto-aware implementation. The core
// application/protojson codec remains available for explicit protojson clients.
func init() {
	encoding.RegisterCodec(protoJSONCodec{})
}

type protoJSONCodec struct{}

func (protoJSONCodec) Name() string { return "json" }

func (protoJSONCodec) Marshal(v any) ([]byte, error) {
	if msg, ok := v.(proto.Message); ok {
		return protoJSONMarshaler.Marshal(msg)
	}
	if marshaler, ok := v.(json.Marshaler); ok {
		return marshaler.MarshalJSON()
	}
	return json.Marshal(v)
}

func (protoJSONCodec) Unmarshal(data []byte, v any) error {
	if len(data) == 0 {
		return nil
	}
	if msg, ok := v.(proto.Message); ok {
		return protoJSONUnmarshaler.Unmarshal(data, msg)
	}
	if unmarshaler, ok := v.(json.Unmarshaler); ok {
		return unmarshaler.UnmarshalJSON(data)
	}
	return json.Unmarshal(data, v)
}

// selectHTTPCodec restricts response media types to JSON and protojson. An
// unsupported Accept header falls back to JSON instead of selecting Kratos's
// XML/YAML codecs, which cannot encode protobuf messages or Kratos errors.
type acceptCandidate struct {
	codec       encoding.Codec
	contentType string
	matched     bool
	quality     float64
	specificity int
	order       int
}

func selectHTTPCodec(values []string) (encoding.Codec, string) {
	candidates := []*acceptCandidate{
		{
			codec:       encoding.GetCodec("protojson"),
			contentType: "application/protojson",
		},
		{
			codec:       encoding.GetCodec("json"),
			contentType: "application/json",
		},
	}
	order := 0
	for _, raw := range values {
		for item := range strings.SplitSeq(raw, ",") {
			order++
			mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(item))
			if err != nil {
				continue
			}
			q := 1.0
			if rawQ, ok := params["q"]; ok {
				parsed, err := strconv.ParseFloat(strings.TrimSpace(rawQ), 64)
				if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) ||
					parsed < 0 || parsed > 1 {
					continue
				}
				q = parsed
			}
			mediaType = strings.ToLower(mediaType)
			for _, candidate := range candidates {
				specificity := acceptSpecificity(mediaType, candidate.contentType)
				if specificity < 0 {
					continue
				}
				if candidate.matched && specificity <= candidate.specificity {
					continue
				}
				candidate.matched = true
				candidate.quality = q
				candidate.specificity = specificity
				candidate.order = order
			}
		}
	}

	var best *acceptCandidate
	for _, candidate := range candidates {
		if !candidate.matched || candidate.codec == nil || candidate.quality <= 0 {
			continue
		}
		if best == nil || candidate.quality > best.quality ||
			(candidate.quality == best.quality && candidate.specificity > best.specificity) ||
			(candidate.quality == best.quality && candidate.specificity == best.specificity &&
				candidate.order < best.order) {
			best = candidate
		}
	}
	if best != nil {
		return best.codec, best.contentType
	}
	return encoding.GetCodec("json"), "application/json"
}

func acceptSpecificity(mediaType, candidate string) int {
	switch mediaType {
	case candidate:
		return 2
	case "application/*":
		return 1
	case "*/*":
		return 0
	default:
		return -1
	}
}

func responseEncoder(w http.ResponseWriter, r *http.Request, v any) error {
	if v == nil {
		return nil
	}
	codec, contentType := selectHTTPCodec(r.Header.Values("Accept"))
	data, err := codec.Marshal(v)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Add("Vary", "Accept")
	_, err = w.Write(data)
	return err
}

func errorEncoder(w http.ResponseWriter, r *http.Request, err error) {
	if err == nil {
		return
	}
	if state := requestStateFromContext(r.Context()); state != nil {
		state.setError(err)
		if state.operation == "" {
			if tr, ok := transport.FromServerContext(r.Context()); ok {
				if operation := transportOperation(tr); operation != "" {
					state.operation = operation
				}
			}
		}
	}

	se := kerrors.FromError(sanitizeError(err))
	codec, contentType := selectHTTPCodec(r.Header.Values("Accept"))
	body, marshalErr := codec.Marshal(se)
	if marshalErr != nil {
		codec = encoding.GetCodec("json")
		contentType = "application/json"
		body, _ = codec.Marshal(se)
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Add("Vary", "Accept")
	w.WriteHeader(int(se.Code))
	_, _ = w.Write(body)
}

func requestDecoder(r *http.Request, v any) error {
	if raw := r.Header.Get("Content-Type"); raw != "" {
		if mediaType, params, err := mime.ParseMediaType(raw); err == nil {
			r.Header.Set("Content-Type", mime.FormatMediaType(strings.ToLower(mediaType), params))
		}
	}

	if err := khttp.DefaultRequestDecoder(r, v); err != nil {
		if state := requestStateFromContext(r.Context()); state != nil && state.bodyExceeded {
			return payloadTooLargeError()
		}
		return err
	}
	return nil
}
