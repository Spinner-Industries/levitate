package handlers

// UploadMaxBody caps the routes that carry a photo or a document inline as
// base64 JSON: a camera photo is sent at full resolution (JPEG quality 0.7),
// and base64 adds a third. It must also fit a db.MaxUserDocumentBytes document
// once base64-encoded (about 6.7 MiB), or a document under that cap is
// refused here. Keep a reverse proxy's request body limit at least this.
const UploadMaxBody = 10 << 20

// BodyLimits lists the routes allowed a body over middleware.DefaultMaxBody,
// keyed "METHOD pattern" as middleware.BodyLimit looks them up.
var BodyLimits = map[string]int64{
	"POST /levitate/v1/user-documents":                         UploadMaxBody,
	"POST /levitate/v1/my-movements":                           UploadMaxBody,
	"PUT /levitate/v1/my-movements/{id}":                       UploadMaxBody,
	"POST /levitate/v1/my-workouts/{id}/exercises":             UploadMaxBody,
	"PUT /levitate/v1/my-workouts/{id}/exercises/{exerciseId}": UploadMaxBody,
	"POST /levitate/v1/admin/movements":                        UploadMaxBody,
	"PUT /levitate/v1/admin/movements/{id}":                    UploadMaxBody,
	"POST /levitate/v1/activities/import/mountain-project":     mountainProjectImportMaxBody,
}
