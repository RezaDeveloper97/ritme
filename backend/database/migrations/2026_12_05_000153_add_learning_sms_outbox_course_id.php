<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

// Schema-only twin of backend-go/db/migrations/00153_learning_sms_per_course.sql: the Go-only «دوره برایت باز شد» SMS
// goes out once per course (learning_sms_outbox.course_id; NULL = a row queued before). No model here.
return new class extends Migration
{
    public function up(): void
    {
        if (! Schema::hasColumn('learning_sms_outbox', 'course_id')) {
            Schema::table('learning_sms_outbox', function (Blueprint $table) {
                $table->foreignId('course_id')->nullable()->after('grant_id')
                    ->constrained('learning_courses')->cascadeOnDelete();
            });
        }
    }

    public function down(): void
    {
        if (Schema::hasColumn('learning_sms_outbox', 'course_id')) {
            Schema::table('learning_sms_outbox', function (Blueprint $table) {
                $table->dropForeign(['course_id']);
                $table->dropIndex('learning_sms_outbox_course_id_foreign');
                $table->dropColumn('course_id');
            });
        }
    }
};
