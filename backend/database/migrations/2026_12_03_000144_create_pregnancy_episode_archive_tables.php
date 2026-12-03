<?php

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

// Schema-only twin of backend-go/db/migrations/00144_pregnancy_episode_archive.sql (finding BE05-1): when a new
// pregnancy starts, the Go API moves the previous pregnancy's weekly logs and week checklist state here. Laravel
// never reads or writes these tables. No model here.
return new class extends Migration
{
    public function up(): void
    {
        Schema::create('pregnancy_weekly_logs_archive', function (Blueprint $table) {
            $table->id();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->unsignedBigInteger('source_id');
            $table->date('episode_lmp_date')->nullable();
            $table->date('episode_due_date')->nullable();
            $table->timestamp('archived_at')->nullable();
            $table->date('log_date');
            $table->integer('pregnancy_week');
            $table->decimal('weight', 5, 2)->nullable();
            $table->json('swelling_locations')->nullable();
            $table->boolean('has_swelling')->nullable();
            $table->boolean('has_shortness_of_breath')->nullable();
            $table->boolean('has_blood_pressure_device')->default(false);
            $table->integer('systolic_pressure')->nullable();
            $table->integer('diastolic_pressure')->nullable();
            $table->decimal('fasting_blood_sugar', 5, 2)->nullable();
            $table->decimal('post_meal_blood_sugar', 5, 2)->nullable();
            $table->string('overall_mood')->nullable();
            $table->boolean('has_anxiety')->nullable();
            $table->string('anxiety_severity')->nullable();
            $table->boolean('has_mood_swings')->nullable();
            $table->string('mood_swings_severity')->nullable();
            $table->boolean('has_depression_feelings')->nullable();
            $table->string('depression_severity')->nullable();
            $table->text('notes')->nullable();
            $table->timestamps();

            $table->index(['user_id', 'archived_at']);
        });

        Schema::create('pregnancy_week_user_state_archive', function (Blueprint $table) {
            $table->id();
            $table->foreignId('user_id')->constrained()->cascadeOnDelete();
            $table->unsignedBigInteger('source_id');
            $table->date('episode_lmp_date')->nullable();
            $table->date('episode_due_date')->nullable();
            $table->timestamp('archived_at')->nullable();
            $table->unsignedTinyInteger('week');
            $table->json('done_task_keys')->nullable();
            $table->timestamps();

            $table->index(['user_id', 'archived_at']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('pregnancy_week_user_state_archive');
        Schema::dropIfExists('pregnancy_weekly_logs_archive');
    }
};
