<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    /**
     * Run the migrations.
     *
     * Twin of backend-go/db/migrations/00143_assistant_department_profile_keys.sql: which parts of the user's shared
     * profile each assistant department sends to the model (JSON array, null = all). Used only by the Go backend:
     * schema and the same seed rows.
     */
    public function up(): void
    {
        if (! Schema::hasColumn('assistant_departments', 'profile_keys')) {
            Schema::table('assistant_departments', function (Blueprint $table) {
                $table->json('profile_keys')->nullable()->after('guardrails');
            });
        }

        $seeds = [
            'sexual_health' => '["cycle","pregnancies","conditions","medications","allergies","recent_logs"]',
            'skin_beauty' => '["cycle","conditions","medications","allergies","recent_logs","labs"]',
            'mental_health' => '["cycle","pregnancies","conditions","medications","recent_logs"]',
        ];
        foreach ($seeds as $code => $keys) {
            DB::table('assistant_departments')->where('code', $code)->whereNull('profile_keys')->update(['profile_keys' => $keys]);
        }
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        if (Schema::hasColumn('assistant_departments', 'profile_keys')) {
            Schema::table('assistant_departments', function (Blueprint $table) {
                $table->dropColumn('profile_keys');
            });
        }
    }
};
