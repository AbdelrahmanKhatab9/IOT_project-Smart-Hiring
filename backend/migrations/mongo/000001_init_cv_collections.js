// MongoDB collection and index initialization for Smart Hiring CV storage.
// Usage:
//   mongosh "mongodb://localhost:27017/smart_hiring" backend/migrations/mongo/000001_init_cv_collections.js

function ensureCollection(database, name, validator) {
  const existing = database.getCollectionNames();
  if (!existing.includes(name)) {
    database.createCollection(name, { validator: validator });
  } else {
    database.runCommand({ collMod: name, validator: validator });
  }
}

ensureCollection(db, "cv_documents", {
  $jsonSchema: {
    bsonType: "object",
    required: ["_id", "job_id", "file_type", "extraction_status", "created_at"],
    properties: {
      _id: { bsonType: "string", description: "application_id primary key" },
      job_id: { bsonType: ["int", "long"] },
      original_filename: { bsonType: "string" },
      file_type: { bsonType: "string" },
      size_bytes: { bsonType: ["int", "long"] },
      extraction_status: { enum: ["SUCCESS", "FAILED"] },
      extraction_error: { bsonType: "string" },
      pages: { bsonType: ["int", "long"] },
      extracted_text: { bsonType: "string" },
      created_at: { bsonType: "date" },
      metadata: { bsonType: "object" }
    }
  }
});

db.cv_documents.createIndex(
  { job_id: 1, created_at: -1 },
  { name: "idx_cv_job_created" }
);

ensureCollection(db, "cv_extraction_history", {
  $jsonSchema: {
    bsonType: "object",
    required: ["application_id", "job_id", "version", "status", "created_at"],
    properties: {
      application_id: { bsonType: "string" },
      job_id: { bsonType: ["int", "long"] },
      version: { bsonType: ["int", "long"] },
      status: { bsonType: "string" },
      extracted_skills: { bsonType: "array" },
      experience: { bsonType: ["double", "int", "long"] },
      education: { bsonType: "string" },
      score: { bsonType: ["double", "int", "long"] },
      created_at: { bsonType: "date" }
    }
  }
});

db.cv_extraction_history.createIndex(
  { application_id: 1, version: -1 },
  { name: "idx_history_app_version" }
);
